package project

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	agents "github.com/asabla/paradise/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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
			Generation int64              `json:"generation"`
			Status     agents.AgentStatus `json:"status"`
		}{agent.Generation, agent.Status}, nil
	}
	return struct {
		APIVersion string            `json:"apiVersion"`
		Kind       string            `json:"kind"`
		Metadata   map[string]string `json:"metadata"`
		Spec       any               `json:"spec"`
	}{agents.GroupVersion.String(), "Agent", map[string]string{"name": agent.Name}, agent.Spec}, nil
}

func (s Agents) Handler() http.Handler {
	mux := http.NewServeMux()
	handler := func(op Operation) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			result, err := s.read(r.Context(), r.PathValue("project"), r.PathValue("agent"), op)
			switch {
			case errors.Is(err, ErrDenied):
				http.Error(w, "project operation denied", http.StatusForbidden)
			case apierrors.IsNotFound(err):
				http.Error(w, "agent not found", http.StatusNotFound)
			case err != nil:
				http.Error(w, "project service unavailable", http.StatusServiceUnavailable)
			default:
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(result)
			}
		}
	}
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}", handler(ReadDefinition))
	mux.HandleFunc("GET /v1/projects/{project}/agents/{agent}/status", handler(ReadStatus))
	return mux
}
