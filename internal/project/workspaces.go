package project

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Workspaces records desired lifecycle in the authorized project namespace.
// The project-facing process has no native OpenShell gateway credentials.
type Workspaces struct {
	Policy *Policy
	Client client.Client
	Audit  *audit.Store
}

func (s Workspaces) Register(m *http.ServeMux) {
	const path = "/v1/projects/{project}/workspaces/{session}"
	m.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, "read") })
	m.HandleFunc("PUT "+path, func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, "create") })
	for _, action := range []string{"stop", "resume", "retire"} {
		m.HandleFunc("POST "+path+"/"+action, func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, action) })
	}
}

type workspaceReply struct {
	UID             string `json:"uid"`
	ResourceVersion string `json:"resourceVersion"`
	Generation      int64  `json:"generation"`
	Desired         string `json:"desired"`
	Phase           string `json:"phase"`
}

func workspaceState(w *agents.AgentWorkspace) workspaceReply {
	phase := w.Status.Phase
	if w.Status.ObservedGeneration != w.Generation || phase == "" {
		phase = "Pending"
	}
	return workspaceReply{string(w.UID), w.ResourceVersion, w.Generation, w.Spec.Desired, phase}
}
func (s Workspaces) serve(w http.ResponseWriter, r *http.Request, action string) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	project, session := r.PathValue("project"), r.PathValue("session")
	req := uuid.NewString()
	target := audit.Target{Project: auditName(project), Agent: "workspace", RequestID: req}
	w.Header().Set("X-Request-ID", req)
	w.Header().Set("Cache-Control", "no-store")
	record := func(result string) error {
		if action == "read" {
			return nil
		}
		finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		return s.Audit.RecordAction(finish, "workspace."+action, target, result)
	}
	answer := func(code int, result string, body any) {
		if err := record(result); err != nil {
			code, body = 503, map[string]string{"code": "audit_unavailable"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
	fail := func(code int, result string) { answer(code, result, map[string]string{"code": result}) }
	op := Run
	if action == "retire" {
		op = Delete
	}
	ns, err := s.Policy.Authorize(ctx, project, op)
	if errors.Is(err, ErrDenied) {
		fail(403, "denied")
		return
	}
	if err != nil {
		fail(503, "unavailable")
		return
	}
	id, err := uuid.Parse(session)
	if err != nil || id == uuid.Nil || id.String() != session || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.URL.RawQuery != "" {
		fail(400, "invalid")
		return
	}
	target.Agent = "ws-" + session
	caller, _ := identity.Caller(ctx)
	owner := agents.WorkspaceOwner{Project: project, Issuer: caller.Issuer, Subject: caller.Subject}
	key := client.ObjectKey{Namespace: ns, Name: target.Agent}
	var ws agents.AgentWorkspace
	err = s.Client.Get(ctx, key, &ws)
	if apierrors.IsNotFound(err) && action == "create" {
		if err = record("received"); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "audit_unavailable"})
			return
		}
		ws = agents.AgentWorkspace{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}, Spec: agents.WorkspaceSpec{Owner: owner, Session: session, Desired: "Running"}}
		err = s.Client.Create(ctx, &ws)
		if apierrors.IsAlreadyExists(err) {
			err = s.Client.Get(ctx, key, &ws)
		}
	}
	if apierrors.IsNotFound(err) {
		fail(404, "denied")
		return
	}
	if apierrors.IsForbidden(err) {
		fail(403, "denied")
		return
	}
	if err != nil {
		fail(503, "unavailable")
		return
	}
	if ws.Spec.Owner.Project != project || ws.Spec.Session != session || (ws.Spec.Owner != owner && action != "retire") {
		fail(404, "denied")
		return
	}
	target.UID, target.ResourceVersion = string(ws.UID), ws.ResourceVersion
	if action == "read" || action == "create" {
		answer(200, "accepted", workspaceState(&ws))
		return
	}
	desired := map[string]string{"stop": "Stopped", "resume": "Running", "retire": "Retired"}[action]
	if r.Header.Get("X-Workspace-UID") != string(ws.UID) || r.Header.Get("If-Match") == "" {
		fail(409, "conflict")
		return
	}
	if ws.Spec.Desired == desired {
		answer(200, "accepted", workspaceState(&ws))
		return
	}
	if ws.Spec.Desired == "Retired" || r.Header.Get("If-Match") != "\""+ws.ResourceVersion+"\"" {
		fail(409, "conflict")
		return
	}
	if err = record("received"); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "audit_unavailable"})
		return
	}
	ws.Spec.Desired = desired
	if err = s.Client.Update(ctx, &ws); err != nil {
		if apierrors.IsConflict(err) {
			fail(409, "conflict")
			return
		}
		fail(503, "unavailable")
		return
	}
	answer(200, "accepted", workspaceState(&ws))
}
