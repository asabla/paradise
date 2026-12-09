// Package feedback records owner-consented, content-free annotations against retained root intervals.
package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	strict "sigs.k8s.io/json"
)

type annotation struct {
	Expected        *int64  `json:"expectedRevision"`
	Consent         *bool   `json:"consent"`
	AllowRegression bool    `json:"allowRegression,omitempty"`
	Verdict         *string `json:"verdict"`
	Reason          *string `json:"reason"`
}

func Handler(verifier *identity.Verifier, policy *project.Policy, name, database string, judge *Judge) (http.Handler, error) {
	if name == "" || database == "" || policy == nil || verifier == nil {
		return nil, errors.New("configure the project, feedback login, policy and verified issuer")
	}
	if _, err := policy.ProvisioningNamespace(name); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	if judge != nil {
		judge.register(mux, name, database, policy)
	}
	mux.HandleFunc("PUT /v1/projects/{project}/runs/{run}/feedback", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if r.PathValue("project") != name {
			w.WriteHeader(403)
			return
		}
		_, err := policy.Authorize(ctx, name, project.Run)
		if errors.Is(err, project.ErrDenied) {
			w.WriteHeader(403)
			return
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		run, err := uuid.Parse(r.PathValue("run"))
		if err != nil || run == uuid.Nil || run.String() != r.PathValue("run") {
			w.WriteHeader(400)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		var a annotation
		issues, err := strict.UnmarshalStrict(body, &a)
		if err != nil || len(issues) != 0 || a.Expected == nil || *a.Expected < 0 || a.Consent == nil || !valid(a) {
			w.WriteHeader(400)
			return
		}
		db, err := routing.Open(ctx, database, name)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		defer db.Close(ctx)
		caller, _ := identity.Caller(ctx)
		response, err := db.Annotate(ctx, run, caller, *a.Expected, *a.Consent, a.AllowRegression, a.Verdict, a.Reason)
		var result struct{ Result string }
		if err != nil || json.Unmarshal(response, &result) != nil {
			w.WriteHeader(503)
			return
		}
		switch result.Result {
		case "missing":
			w.WriteHeader(404)
		case "conflict":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(409)
			_, _ = w.Write(response)
		case "recorded", "withdrawn", "unsampled":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(response)
		default:
			w.WriteHeader(503)
		}
	})
	return verifier.Authenticated(mux), nil
}
func valid(a annotation) bool {
	if !*a.Consent {
		return a.Verdict == nil && a.Reason == nil && !a.AllowRegression
	}
	if a.Verdict == nil || a.Reason == nil || (*a.Verdict != "helpful" && *a.Verdict != "unhelpful") {
		return false
	}
	switch *a.Reason {
	case "correctness", "latency", "usability", "other":
		return true
	}
	return false
}
