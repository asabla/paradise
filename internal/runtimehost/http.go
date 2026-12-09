package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/google/uuid"
	strictjson "sigs.k8s.io/json"
)

type host struct {
	engine    *Engine
	policy    *project.Policy
	approvals *audit.ApprovalStore
}

func Handler(e *Engine, verifier *identity.Verifier, policy *project.Policy, approvals *audit.ApprovalStore, fixtureApprovals bool, clients Protocols) http.Handler {
	e.disableApprovals = approvals == nil && !fixtureApprovals
	h := host{e, policy, approvals}
	public := http.NewServeMux()
	for _, path := range []string{"GET /healthz", "GET /readyz"} {
		public.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	public.HandleFunc("GET "+runtimev1.DiscoveryPath, func(w http.ResponseWriter, _ *http.Request) {
		d := runtimev1.Description{ProtocolVersion: runtimev1.ProtocolVersion}
		for _, name := range []string{"service", "job", "session"} {
			profile := runtimev1.Profile{Name: name, Persistence: "process", Streaming: true, Cancellation: true, Approvals: !e.disableApprovals}
			if e.sessions != nil && name == "session" {
				profile.Persistence = "checkpoint"
				profile.RestartRecovery = true
			}
			d.Profiles = append(d.Profiles, profile)
		}
		respond(w, http.StatusOK, d)
	})
	private := http.NewServeMux()
	const base = "/runtime/v1/projects/{project}/runs"
	public.HandleFunc("POST /runtime/v1/origin-challenge", h.origin)
	private.HandleFunc("GET "+base+"/{id}/origin-receipt", h.receipt)
	private.HandleFunc("GET "+base+"/{id}/observation", h.observation)
	private.HandleFunc("POST "+base, h.submit)
	private.HandleFunc("GET "+base+"/{id}", h.status)
	private.HandleFunc("GET "+base+"/{id}/events", h.events)
	private.HandleFunc("POST "+base+"/{id}/cancel", h.cancel)
	private.HandleFunc("POST "+base+"/{id}/approvals/{approval}", h.decide)
	public.Handle("/runtime/v1/projects/", verifier.Authenticated(private))
	clients.register(public, h, verifier)
	return public
}

func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, reason string) {
	respond(w, code, map[string]string{"code": reason})
}
func runError(w http.ResponseWriter, err error) {
	switch err {
	case errMissing:
		problem(w, 404, err.Error())
	case errExpired:
		problem(w, 410, err.Error())
	case errBusy, errTransition:
		problem(w, 409, err.Error())
	case errCursor:
		problem(w, 400, err.Error())
	case errFull:
		problem(w, 429, err.Error())
	default:
		problem(w, 503, "service_unavailable")
	}
}
func (h host) caller(w http.ResponseWriter, r *http.Request, op project.Operation) (scope, bool) {
	s := scope{project: r.PathValue("project")}
	s.principal, _ = identity.Caller(r.Context())
	if h.approvals != nil && s.project != h.approvals.Project() {
		problem(w, 403, "project_access_denied")
		return scope{}, false
	}
	_, err := h.policy.Authorize(r.Context(), s.project, op)
	if errors.Is(err, project.ErrDenied) {
		problem(w, 403, "project_access_denied")
		return scope{}, false
	}
	if err != nil {
		problem(w, 503, "service_unavailable")
		return scope{}, false
	}
	return s, true
}
func body(w http.ResponseWriter, r *http.Request, dst any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		problem(w, 413, "request_too_large")
		return false
	}
	problems, err := strictjson.UnmarshalStrict(b, dst)
	if err != nil || len(problems) > 0 {
		problem(w, 400, "invalid_request")
		return false
	}
	return true
}
func (h host) submit(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	var in Invocation
	if !body(w, r, &in) {
		return
	}
	if len(in.Input) == 0 || (in.Profile != "service" && in.Profile != "job" && in.Profile != "session") || (in.Session != "" && in.Profile != "session") {
		problem(w, 400, "invalid_request")
		return
	}
	s, err := h.engine.submit(r.Context(), caller, in)
	if err != nil {
		runError(w, err)
		return
	}
	w.Header().Set("Location", r.URL.EscapedPath()+"/"+s.ID)
	respond(w, 202, s)
}
func (h host) status(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	s, err := h.engine.status(caller, r.PathValue("id"))
	if err != nil {
		runError(w, err)
		return
	}
	respond(w, 200, s)
}
func (h host) cancel(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Stop)
	if !ok {
		return
	}
	if err := h.engine.cancelRun(caller, r.PathValue("id")); err != nil {
		runError(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h host) decide(w http.ResponseWriter, r *http.Request) {
	if h.engine.disableApprovals {
		problem(w, 503, "approval_audit_unconfigured")
		return
	}
	id, approval := r.PathValue("id"), r.PathValue("approval")
	request := uuid.NewString()
	w.Header().Set("X-Request-ID", request)
	w.Header().Set("Cache-Control", "no-store")
	operation := "run.approval"
	record := func(result string) bool {
		if h.approvals == nil {
			return true
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer cancel()
		if err := h.approvals.Record(ctx, id, approval, request, operation, result); err != nil {
			problem(w, 503, "audit_unavailable")
			return false
		}
		return true
	}
	caller := scope{project: r.PathValue("project")}
	caller.principal, _ = identity.Caller(r.Context())
	_, err := h.policy.Authorize(r.Context(), caller.project, project.ApproveRun)
	if errors.Is(err, project.ErrDenied) || (h.approvals != nil && caller.project != h.approvals.Project()) {
		if record("denied") {
			problem(w, 403, "project_access_denied")
		}
		return
	}
	if err != nil {
		if record("unavailable") {
			problem(w, 503, "service_unavailable")
		}
		return
	}
	var decision struct {
		Allow *bool `json:"allow"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		if record("invalid") {
			problem(w, 413, "request_too_large")
		}
		return
	}
	issues, err := strictjson.UnmarshalStrict(raw, &decision)
	if err != nil || len(issues) != 0 || decision.Allow == nil {
		if record("invalid") {
			problem(w, 400, "invalid_request")
		}
		return
	}
	operation = "run.approval.deny"
	if *decision.Allow {
		operation = "run.approval.allow"
	}
	if !record("received") {
		return
	}
	if err := h.engine.decide(caller, id, approval, *decision.Allow); err != nil {
		result := "conflict"
		if errors.Is(err, errMissing) {
			result = "denied"
		}
		if record(result) {
			runError(w, err)
		}
		return
	}
	if !record("accepted") {
		return
	}
	w.WriteHeader(204)
}
func (h host) events(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	var cursor uint64
	values := r.URL.Query()
	if len(values) > 0 {
		raw := values["after"]
		if len(values) != 1 || len(raw) != 1 {
			runError(w, errCursor)
			return
		}
		v, err := strconv.ParseUint(raw[0], 10, 64)
		if err != nil {
			runError(w, errCursor)
			return
		}
		cursor = v
	}
	// Every response has a bounded lifetime. Reconnects verify identity again.
	deadline := time.Now().Add(15 * time.Second)
	if expires := identity.ValidUntil(r.Context()); expires.Before(deadline) {
		deadline = expires
	}
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	ctl := http.NewResponseController(w)
	started := false
	for {
		if ctx.Err() != nil {
			return
		}
		batch, changed, end, err := h.engine.replay(caller, r.PathValue("id"), cursor)
		if err != nil {
			if !started {
				runError(w, err)
			} else if err == errExpired {
				_, _ = io.WriteString(w, "event: error\ndata: {\"code\":\"cursor_expired\"}\n\n")
			}
			return
		}
		if _, err = h.policy.Authorize(ctx, caller.project, project.Run); err != nil {
			if !started {
				if errors.Is(err, project.ErrDenied) {
					problem(w, 403, "project_access_denied")
				} else {
					problem(w, 503, "service_unavailable")
				}
			}
			return
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			started = true
		}
		for _, event := range batch {
			data, err := json.Marshal(event)
			if err != nil {
				return
			}
			if _, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.Sequence, event.Type, data); err != nil {
				return
			}
			cursor = event.Sequence
		}
		if ctl.Flush() != nil || end {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}
