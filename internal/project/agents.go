package project

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/contract"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Agents checks authorization before accessing storage, including when a
// service caller reaches it independently of the HTTP handlers.
type Agents struct {
	Policy *Policy
	Reader client.Reader
}

func (s Agents) read(ctx context.Context, project, name string, op Operation) (any, error) {
	namespace, err := s.Policy.Authorize(ctx, project, op)
	if err != nil {
		return nil, err
	}
	if len(validation.IsDNS1123Label(name)) != 0 {
		return nil, apierrors.NewNotFound(agents.GroupVersion.WithResource("agents").GroupResource(), name)
	}
	var agent agents.Agent
	if err = s.Reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &agent); err != nil {
		return nil, err
	}
	if op == ReadStatus {
		return struct {
			Generation    int64                `json:"generation"`
			Status        agents.AgentStatus   `json:"status"`
			Preconditions metav1.Preconditions `json:"preconditions"`
		}{agent.Generation, agent.Status, metav1.Preconditions{UID: &agent.UID, ResourceVersion: &agent.ResourceVersion}}, nil
	}
	return contract.Manifest{APIVersion: agents.GroupVersion.String(), Kind: "Agent", Metadata: contract.Metadata{Name: agent.Name}, Spec: agent.Spec}, nil
}

func (s Agents) Handler() http.Handler {
	mux := http.NewServeMux()
	handler := func(op Operation) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			result, err := s.read(r.Context(), r.PathValue("project"), r.PathValue("agent"), op)
			respond(w, result, err)
		}
	}
	mux.HandleFunc("GET /v1/projects/{project}/agents", func(w http.ResponseWriter, r *http.Request) {
		page, err := s.Catalog(r.Context(), r.PathValue("project"), r.URL.RawQuery)
		respond(w, page, err)
	})
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}/releases", func(w http.ResponseWriter, r *http.Request) {
		page, err := s.Releases(r.Context(), r.PathValue("project"), r.PathValue("agent"), r.URL.RawQuery)
		respond(w, page, err)
	})
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}", handler(ReadDefinition))
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}/status", handler(ReadStatus))
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}/revisions", func(w http.ResponseWriter, r *http.Request) {
		page, err := s.Revisions(r.Context(), r.PathValue("project"), r.PathValue("agent"), r.URL.RawQuery)
		respond(w, page, err)
	})
	return mux
}

func respond(w http.ResponseWriter, result any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err == nil {
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	code, status := "service_unavailable", http.StatusServiceUnavailable
	switch {
	case errors.Is(err, ErrDenied):
		code, status = "project_access_denied", http.StatusForbidden
	case errors.Is(err, errInvalidPage), apierrors.IsBadRequest(err):
		code, status = "invalid_request", http.StatusBadRequest
	case apierrors.IsNotFound(err):
		code, status = "agent_not_found", http.StatusNotFound
	case apierrors.IsResourceExpired(err), apierrors.IsGone(err):
		code, status = "page_expired", http.StatusGone
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Code string `json:"code"`
	}{code})
}
