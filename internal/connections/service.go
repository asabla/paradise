package connections

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/projectdb"
	"github.com/google/uuid"
	strict "sigs.k8s.io/json"
)

type Service struct {
	Project, Registry, Database string
	Policy                      *project.Policy
}

type description struct {
	Name     string `json:"name"`
	Tool     string `json:"tool"`
	Protocol string `json:"protocol"`
	Revision string `json:"revision"`
	Approval bool   `json:"approvalRequired"`
}

func (s Service) Handler() http.Handler {
	mux := http.NewServeMux()
	const base = "/v1/projects/{project}/connections"
	mux.HandleFunc("GET "+base, s.catalog)
	limit := make(chan struct{}, 8)
	mux.HandleFunc("POST "+base+"/{name}/business-hours", func(w http.ResponseWriter, r *http.Request) {
		select {
		case limit <- struct{}{}:
			defer func() { <-limit }()
		default:
			w.WriteHeader(429)
			return
		}
		s.invoke(w, r)
	})
	return mux
}
func (s Service) allowed(w http.ResponseWriter, r *http.Request) bool {
	if r.PathValue("project") != s.Project {
		w.WriteHeader(403)
		return false
	}
	_, err := s.Policy.Authorize(r.Context(), s.Project, project.Run)
	if errors.Is(err, project.ErrDenied) {
		w.WriteHeader(403)
		return false
	}
	if err != nil {
		w.WriteHeader(503)
		return false
	}
	if r.URL.RawQuery != "" {
		w.WriteHeader(400)
		return false
	}
	return true
}
func (s Service) catalog(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r) {
		return
	}
	entries, err := load(s.Registry, s.Project)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	items := make([]description, 0, len(entries))
	for _, c := range entries {
		items = append(items, description{c.Name, toolName, protocol, c.revision, c.Approval})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"connections": items})
}

func (s Service) resolve(name string) (connection, int) {
	entries, err := load(s.Registry, s.Project)
	if err != nil {
		return connection{}, 503
	}
	for _, e := range entries {
		if e.Name == name {
			return e, 200
		}
	}
	return connection{}, 404
}

func (s Service) invoke(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r) {
		return
	}
	entry, status := s.resolve(r.PathValue("name"))
	if status != 200 {
		w.WriteHeader(status)
		return
	}
	var in struct {
		Day      string     `json:"weekday"`
		Approval *uuid.UUID `json:"approval,omitempty"`
		Revision string     `json:"revision"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	issues, err := strict.UnmarshalStrict(raw, &in)
	if err != nil || len(issues) > 0 || !slices.Contains(days, in.Day) {
		w.WriteHeader(400)
		return
	}
	if in.Revision != entry.revision {
		w.WriteHeader(409)
		return
	}
	person, ok := identity.Caller(r.Context())
	if !ok {
		w.WriteHeader(401)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	db, err := projectdb.Connect(ctx, s.Database)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer db.Close(context.Background())
	id := uuid.New()
	w.Header().Set("X-Request-ID", id.String())
	var permitted bool
	err = db.QueryRow(ctx, "SELECT paradise_connections.begin_call($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.Project, person.Issuer, person.Subject, entry.Name, entry.revision, in.Day, entry.Approval, in.Approval, id).Scan(&permitted)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	if !permitted {
		w.WriteHeader(403)
		return
	}
	outcome := "unavailable"
	status = 503
	var result string
	// Reconfirm the reviewed revision and current grant after committing intent.
	current, found := s.resolve(entry.Name)
	if _, err = s.Policy.Authorize(ctx, s.Project, project.Run); errors.Is(err, project.ErrDenied) || found == 404 || (found == 200 && current.revision != entry.revision) {
		outcome, status = "denied", 403
	} else if found == 200 && err == nil {
		result, err = current.call(ctx, in.Day)
		if err == nil {
			if _, err = s.Policy.Authorize(ctx, s.Project, project.Run); err == nil {
				latest, found := s.resolve(entry.Name)
				if found == 200 && latest.revision == entry.revision {
					outcome, status = "succeeded", 200
				}
			} else if errors.Is(err, project.ErrDenied) {
				outcome, status = "denied", 403
			}
		}
	}
	ack, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	if _, err = db.Exec(ack, "SELECT paradise_connections.finish_call($1,$2,$3)", s.Project, id, outcome); err != nil {
		w.WriteHeader(503)
		return
	}
	if status != 200 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"hours": result, "requestId": id.String()})
}
