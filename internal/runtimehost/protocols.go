package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"k8s.io/apimachinery/pkg/util/validation"
)

// Protocols binds a single advertised Agent and project to an existing runtime.
type Protocols struct{ Origin, Project, Agent string }

func (p Protocols) Validate() error {
	if p == (Protocols{}) {
		return nil
	}
	u, err := url.Parse(p.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.String() != p.Origin || len(validation.IsDNS1123Label(p.Project)) != 0 || len(validation.IsDNS1123Label(p.Agent)) != 0 {
		return errors.New("protocol clients require an HTTPS public origin, project and Agent name")
	}
	return nil
}

func (p Protocols) register(public *http.ServeMux, h host, verifier *identity.Verifier) {
	if p == (Protocols{}) {
		return
	}
	public.Handle("POST /ag-ui", verifier.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("project", p.Project)
		h.uiRun(w, r)
	})))
	api := http.NewServeMux()
	api.HandleFunc("POST /a2a/message:send", h.a2aSend)
	api.HandleFunc("POST /a2a/message:stream", h.a2aSend)
	api.HandleFunc("GET /a2a/tasks/{action}", h.a2aTask)
	api.HandleFunc("POST /a2a/tasks/{action}", h.a2aTask)
	api.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { a2aProblem(w, 400, "unsupported-operation") })
	public.Handle("GET /.well-known/agent-card.json", http.HandlerFunc(p.card))
	public.Handle("/a2a/", verifier.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("project", p.Project)
		w.Header().Set("Cache-Control", "no-store")
		q, err := url.ParseQuery(r.URL.RawQuery)
		v := r.Header.Get("A2A-Version")
		if values, ok := q["A2A-Version"]; ok {
			if len(values) != 1 || (v != "" && v != values[0]) {
				a2aProblem(w, 400, "version-not-supported")
				return
			}
			v = values[0]
			q.Del("A2A-Version")
		}
		if v != "1.0" {
			a2aProblem(w, 400, "version-not-supported")
			return
		}
		if err != nil || len(q) > 0 || r.Header.Get("A2A-Extensions") != "" {
			a2aProblem(w, 400, "unsupported-operation")
			return
		}
		api.ServeHTTP(w, r)
	})))
}

func (p Protocols) card(w http.ResponseWriter, _ *http.Request) {
	respond(w, 200, map[string]any{
		"name": p.Agent, "description": "Process one text message in the configured project.", "version": "0.5.0",
		"supportedInterfaces": []any{map[string]string{"url": p.Origin + "/a2a", "protocolBinding": "HTTP+JSON", "protocolVersion": "1.0"}},
		"capabilities":        map[string]bool{"streaming": true}, "defaultInputModes": []string{"text/plain"}, "defaultOutputModes": []string{"text/plain"},
		"securitySchemes":      map[string]any{"oidcBearer": map[string]any{"httpAuthSecurityScheme": map[string]string{"scheme": "Bearer", "bearerFormat": "JWT"}}},
		"securityRequirements": []any{map[string]any{"schemes": map[string]any{"oidcBearer": map[string]any{"list": []string{}}}}},
		"skills":               []any{map[string]any{"id": "text", "name": "Text turn", "description": "Submit a text message and read the reply.", "tags": []string{"text"}}},
	})
}

func a2aProblem(w http.ResponseWriter, code int, kind string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "https://a2a-protocol.org/errors/" + kind, "title": kind, "status": code})
}

func sendFrame(w http.ResponseWriter, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

// waitStatus observes state and the change notification under the same lock.
func (e *Engine) waitStatus(caller scope, id string) (Status, <-chan struct{}, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(caller, id, true)
	if err != nil {
		return Status{}, nil, err
	}
	return r.Status, r.changed, nil
}

func (h host) observeClient(r *http.Request, caller scope, id string, visit func(Status) (bool, error)) error {
	deadline := time.Now().Add(15 * time.Second)
	if expiry := identity.ValidUntil(r.Context()); expiry.Before(deadline) {
		deadline = expiry
	}
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := h.policy.Authorize(ctx, caller.project, project.Run); err != nil {
			return err
		}
		s, changed, err := h.engine.waitStatus(caller, id)
		if err != nil {
			return err
		}
		done, err := visit(s)
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
