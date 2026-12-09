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
	err = g.Budget.Reserve(r.Context(), req.MaxTokens)
	if errors.Is(err, ErrBudget) {
		http.Error(w, "daily output budget exhausted", http.StatusTooManyRequests)
		return
	}
	if err != nil {
		http.Error(w, "budget unavailable", http.StatusServiceUnavailable)
		return
	}
	start := time.Now()
	result, status := g.infer(r.Context(), req)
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
func (g *Gateway) infer(ctx context.Context, r request) ([]byte, int) {
	payload, err := json.Marshal(r)
	if err != nil {
		return nil, http.StatusBadRequest
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, g.backend+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	q.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(q)
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusBadRequest {
		return nil, http.StatusBadRequest
	}
	if res.StatusCode != http.StatusOK {
		return nil, http.StatusServiceUnavailable
	}
	const limit = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var result struct {
		Model   string `json:"model"`
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
		Usage struct {
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil || result.Model != g.Model || len(result.Choices) != 1 || result.Choices[0].Message.Role != "assistant" || result.Usage.CompletionTokens < 0 || result.Usage.CompletionTokens > r.MaxTokens {
		return nil, http.StatusBadGateway
	}
	return raw, http.StatusOK
}
