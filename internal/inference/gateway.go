package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/project"
	"k8s.io/apimachinery/pkg/util/validation"
	strict "sigs.k8s.io/json"
)

type Gateway struct {
	Project, Model string
	Policy         *project.Policy
	Budget         Budget
	backend        string
	metrics        *metrics
	traces         *runObserver
	client         *http.Client
}

func New(projectName, model, origin string, policy *project.Policy, budget Budget) (*Gateway, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Port() == "" {
		return nil, errors.New("expected a local model HTTP origin and explicit port")
	}
	host := u.Hostname()
	p := strings.Split(host, ".")
	cluster := len(p) == 3 && p[2] == "svc" && len(validation.IsDNS1123Label(p[0])) == 0 && len(validation.IsDNS1123Label(p[1])) == 0
	if !cluster && !(net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback()) {
		return nil, errors.New("model endpoint must be a Kubernetes Service or loopback address")
	}
	if policy == nil || budget.Client == nil || budget.Project != projectName || budget.Model != model || budget.Namespace == "" || len(validation.IsDNS1123Label(projectName)) != 0 || len(validation.IsDNS1123Label(model)) != 0 {
		return nil, errors.New("expected a configured project, model and matching budget")
	}
	client := &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext, MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Gateway{Project: projectName, Model: model, Policy: policy, Budget: budget, backend: origin, client: client}, nil
}

// EnableMetrics binds scraping to an operator-selected subject at the configured issuer.
func (g *Gateway) EnableMetrics(subject string) {
	if subject != "" {
		g.metrics = newMetrics(subject)
	}
}

type modelUsage struct {
	Input  *int64 `json:"prompt_tokens"`
	Output *int64 `json:"completion_tokens"`
	Total  *int64 `json:"total_tokens"`
}

func (u *modelUsage) valid(limit int64) bool {
	if u == nil {
		return true
	}
	if u.Input != nil && (*u.Input < 0 || *u.Input > 1<<31-1) {
		return false
	}
	if u.Output != nil && (*u.Output < 0 || *u.Output > limit) {
		return false
	}
	if u.Total != nil && (*u.Total < 0 || *u.Total > 1<<32 || (u.Input != nil && u.Output != nil && *u.Total != *u.Input+*u.Output)) {
		return false
	}
	return true
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type choices struct {
	Choice []string `json:"choice"`
}
type request struct {
	Output      *choices  `json:"structured_outputs,omitempty"`
	Model       string    `json:"model"`
	Messages    []message `json:"messages"`
	MaxTokens   int64     `json:"max_tokens"`
	Temperature *float64  `json:"temperature,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	prefix := "/v1/projects/" + g.Project + "/model/v1/"
	if !strings.HasPrefix(r.URL.Path, prefix) || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if _, err := g.Policy.Authorize(r.Context(), g.Project, project.Run); err != nil {
		http.Error(w, "project access denied", http.StatusForbidden)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, prefix)
	if path == "metrics" && r.Method == http.MethodGet && g.metrics != nil {
		g.metrics.serve(w, r)
		return
	}
	if r.Method == http.MethodGet && path == "models" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": []map[string]string{{"id": g.Model, "object": "model", "owned_by": "paradise"}}})
		return
	}
	if r.Method != http.MethodPost || path != "chat/completions" {
		http.NotFound(w, r)
		return
	}
	var req request
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	if err != nil {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	problems, err := strict.UnmarshalStrict(raw, &req)
	if err != nil || len(problems) > 0 || !req.valid() {
		http.Error(w, "invalid chat request", http.StatusBadRequest)
		return
	}
	if req.Model != g.Model {
		http.Error(w, "unknown model", http.StatusNotFound)
		return
	}
	binding, code := g.bindRun(r)
	if code != 0 {
		http.Error(w, http.StatusText(code), code)
		return
	}
	start := time.Now()
	err = g.Budget.Reserve(r.Context(), req.MaxTokens)
	if errors.Is(err, ErrBudget) {
		g.metrics.observe(start, "quota_exceeded", nil)
		http.Error(w, "daily output budget exhausted", http.StatusTooManyRequests)
		return
	}
	if err != nil {
		g.metrics.observe(start, "budget_unavailable", nil)
		http.Error(w, "budget unavailable", http.StatusServiceUnavailable)
		return
	}
	modelStart := time.Now()
	result, usage, status := g.infer(r.Context(), req)
	outcome := "succeeded"
	if status != http.StatusOK {
		outcome = "failed"
		if r.Context().Err() != nil {
			outcome = "cancelled"
		}
	}
	end := modelStart.Add(time.Since(modelStart))
	g.metrics.observe(start, outcome, usage)
	if binding != nil {
		g.traces.report(w, r, *binding, modelStart, end, outcome, usage)
	}
	slog.Info("model inference", "model", g.Model, "status", status, "reserved_output_tokens", req.MaxTokens, "duration_ms", time.Since(start).Milliseconds())
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(result)
}

func (r request) valid() bool {
	if r.Output != nil && !slices.Equal(r.Output.Choice, []string{"OK", "REVIEW"}) {
		return false
	}
	if r.Model == "" || r.MaxTokens < 1 || r.MaxTokens > 256 || r.Stream || len(r.Messages) == 0 || len(r.Messages) > 32 {
		return false
	}
	if r.Temperature != nil && (*r.Temperature < 0 || *r.Temperature > 2) {
		return false
	}
	for _, m := range r.Messages {
		if (m.Role != "system" && m.Role != "user" && m.Role != "assistant") || m.Content == "" {
			return false
		}
	}
	return true
}
func (g *Gateway) infer(ctx context.Context, r request) ([]byte, *modelUsage, int) {
	payload, err := json.Marshal(r)
	if err != nil {
		return nil, nil, http.StatusBadRequest
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, g.backend+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, nil, http.StatusServiceUnavailable
	}
	q.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(q)
	if err != nil {
		return nil, nil, http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusBadRequest {
		return nil, nil, http.StatusBadRequest
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, http.StatusServiceUnavailable
	}
	const limit = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var result struct {
		Model   string `json:"model"`
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
		Usage *modelUsage `json:"usage"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil || result.Model != g.Model || len(result.Choices) != 1 || result.Choices[0].Message.Role != "assistant" || !result.Usage.valid(r.MaxTokens) {
		return nil, nil, http.StatusBadGateway
	}
	return raw, result.Usage, http.StatusOK
}
