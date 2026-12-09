package traceingress

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	strict "sigs.k8s.io/json"
)

func redactCapture(body []byte, labels []string) ([]byte, *string, error) {
	var fields map[string]json.RawMessage
	if issues, err := strict.UnmarshalStrict(body, &fields); err != nil || len(issues) != 0 || fields == nil {
		return nil, nil, errors.New("invalid observation")
	}
	capture, ok := fields["capture"]
	if !ok {
		return body, nil, nil
	}
	delete(fields, "capture")
	var content map[string]json.RawMessage
	if issues, err := strict.UnmarshalStrict(capture, &content); err != nil || len(issues) != 0 || content == nil {
		return nil, nil, errors.New("invalid capture")
	}
	var selected *string
	var category string
	if raw, ok := content["category"]; ok && json.Unmarshal(raw, &category) == nil && slices.Contains(labels, category) {
		selected = &category
	}
	sanitized, err := json.Marshal(fields)
	return sanitized, selected, err
}

// Reporters retry one logical observation with the same UUID. The derived
// child span ID is scoped to the reporter source and the authoritative run.
func observationID(source, run string, key uuid.UUID) string {
	sum := sha256.Sum256([]byte(source + "\x00" + run + "\x00" + key.String()))
	return hex.EncodeToString(sum[:8])
}

var pageCursor = regexp.MustCompile("^[0-9a-f]{16}$")

func Reader(verifier *identity.Verifier, policy *project.Policy, name, database string) (http.Handler, error) {
	if name == "" || database == "" || policy == nil || verifier == nil {
		return nil, errors.New("project, scoped reader, policy and verified issuer required")
	}
	if _, err := policy.ProvisioningNamespace(name); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/projects/{project}/runs/{run}/trace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.PathValue("project") != name {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		run, err := uuid.Parse(r.PathValue("run"))
		after := r.URL.Query().Get("after")
		if err != nil || run == uuid.Nil || run.String() != r.PathValue("run") || (after != "" && !pageCursor.MatchString(after)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, authErr := policy.Authorize(ctx, name, project.Run)
		if authErr != nil && !errors.Is(authErr, project.ErrDenied) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		db, err := routing.Open(ctx, database, name)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer db.Close(ctx)
		p, _ := identity.Caller(ctx)
		request := uuid.New()
		w.Header().Set("X-Request-ID", request.String())
		body, err := db.ReadTrace(ctx, run, p, authErr == nil, request, after)
		var status struct{ Result string }
		if err != nil || json.Unmarshal(body, &status) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch status.Result {
		case "read":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		case "denied":
			w.WriteHeader(http.StatusForbidden)
		case "missing":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	return verifier.Authenticated(mux), nil
}
