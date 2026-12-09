package feedback

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/util/validation"
	strict "sigs.k8s.io/json"
)

type Judge struct {
	Origin, CA, Token, Model, Weights string
	client                            *http.Client
}

var weightsDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func (j *Judge) Configure() error {
	u, err := url.Parse(j.Origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || j.Token == "" || len(validation.IsDNS1123Label(j.Model)) > 0 || !weightsDigest.MatchString(j.Weights) {
		return errors.New("configure the approved judge gateway, credential, model and weight digest")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if u.Scheme == "https" {
		raw, err := os.ReadFile(j.CA)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(raw) {
			return errors.New("configure the private judge gateway CA")
		}
		tlsConfig.RootCAs = roots
	} else if u.Scheme != "http" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return errors.New("judge gateway requires private HTTPS or literal loopback")
	}
	j.client = &http.Client{Timeout: 45 * time.Second, Transport: &http.Transport{TLSClientConfig: tlsConfig, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return nil
}

type judgment struct {
	Result  string `json:"result"`
	Rating  string `json:"rating,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Latency bool   `json:"latencyPassed,omitempty"`
}

func (j *Judge) infer(ctx context.Context, projectName string, obs judgment) (string, error) {
	if (obs.Rating != "helpful" && obs.Rating != "unhelpful") || (obs.Reason != "correctness" && obs.Reason != "latency" && obs.Reason != "usability" && obs.Reason != "other") {
		return "", errors.New("unknown observation category")
	}
	latency := "missed"
	if obs.Latency {
		latency = "met"
	}
	body, _ := json.Marshal(map[string]any{"model": j.Model, "messages": []map[string]string{{"role": "system", "content": "Triage synthetic feedback categories. Choose REVIEW for unhelpful feedback or a missed latency target. Otherwise choose OK."}, {"role": "user", "content": "Rating: " + obs.Rating + ". Category: " + obs.Reason + ". Latency target: " + latency + "."}}, "temperature": 0, "max_tokens": 8, "structured_outputs": map[string]any{"choice": []string{"OK", "REVIEW"}}})
	token, err := os.ReadFile(j.Token)
	if err != nil || len(token) > 16<<10 || strings.TrimSpace(string(token)) == "" {
		return "", errors.New("judge credential unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", j.Origin+"/v1/projects/"+projectName+"/model/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	res, err := j.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errors.New("judge gateway unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	var out struct {
		Model   string
		Choices []struct {
			Message struct{ Role, Content string }
		}
	}
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &out) != nil || out.Model != j.Model || len(out.Choices) != 1 || out.Choices[0].Message.Role != "assistant" {
		return "unknown", nil
	}
	switch strings.TrimSpace(out.Choices[0].Message.Content) {
	case "OK":
		return "ok", nil
	case "REVIEW":
		return "review", nil
	}
	return "unknown", nil
}

func (j *Judge) register(mux *http.ServeMux, name, database string, policy *project.Policy) {
	limit := make(chan struct{}, 2)
	mux.HandleFunc("POST /v1/projects/{project}/runs/{run}/feedback/judgment", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("project") != name {
			w.WriteHeader(403)
			return
		}
		allowed := func() bool {
			_, err := policy.Authorize(r.Context(), name, project.Run)
			if errors.Is(err, project.ErrDenied) {
				w.WriteHeader(403)
				return false
			}
			if err != nil {
				w.WriteHeader(503)
				return false
			}
			return true
		}
		if !allowed() {
			return
		}
		run, err := uuid.Parse(r.PathValue("run"))
		if err != nil || run.String() != r.PathValue("run") || run == uuid.Nil {
			w.WriteHeader(400)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		var choice struct {
			Revision int64 `json:"revision"`
			Consent  bool  `json:"consent"`
		}
		issues, err := strict.UnmarshalStrict(raw, &choice)
		if err != nil || len(issues) > 0 || choice.Revision < 1 || !choice.Consent {
			w.WriteHeader(400)
			return
		}
		select {
		case limit <- struct{}{}:
			defer func() { <-limit }()
		default:
			w.WriteHeader(429)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		db, err := routing.Open(ctx, database, name)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		defer db.Close(ctx)
		p, _ := identity.Caller(ctx)
		ticket := uuid.New()
		store := func(answer *string) (judgment, []byte, error) {
			data, err := db.Judgment(ctx, run, p, choice.Revision, j.Model, j.Weights, ticket, answer)
			var v judgment
			if err == nil {
				err = json.Unmarshal(data, &v)
			}
			return v, data, err
		}
		v, data, err := store(nil)
		if err == nil && v.Result == "reserved" {
			if !allowed() {
				return
			}
			answer, e := j.infer(ctx, name, v)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			if !allowed() {
				return
			}
			v, data, err = store(&answer)
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		switch v.Result {
		case "recorded":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(data)
		case "missing":
			w.WriteHeader(404)
		case "disabled":
			w.WriteHeader(403)
		case "busy", "changed":
			w.WriteHeader(409)
		default:
			w.WriteHeader(503)
		}
	})
}
