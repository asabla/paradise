package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
)

type RunExplorer struct {
	Project, Database string
	Policy            *project.Policy
	Workspaces        bool
	EvaluationOnly    bool
}
type observedSpan struct {
	SpanID, Source, StartTimeUnixNano, EndTimeUnixNano, Category string
	Duration                                                     string
	StartUTC, EndUTC                                             string
	DurationNS                                                   int64
}
type runView struct {
	Title, Section, Project, RunID, SessionID, AgentUID, ReleaseUID, TraceID, RootSpanID, Result, Message, Next, Source string
	Projects, CanExplore, CanSessions                                                                                   bool
	Tab                                                                                                                 string
	MaxDurationNS                                                                                                       int64
	WorkspaceURL                                                                                                        string
	Directory                                                                                                           retainedDirectory
	Observations                                                                                                        []observedSpan
	Evaluation                                                                                                          *struct {
		Verdict     string `json:"verdict"`
		Reason      string `json:"reason"`
		Baseline    string `json:"baseline"`
		Judge       string `json:"judge"`
		Revision    int64  `json:"revision"`
		ThresholdMs int64  `json:"thresholdMs"`
		Passed      bool   `json:"passed"`
	}
}

var spanCursor = regexp.MustCompile(`^[0-9a-f]{16}$`)
var runTemplate = template.Must(template.ParseFS(assets, "static/shell.html", "static/run.html", "static/workspace.html"))

func renderRun(w http.ResponseWriter, status int, v runView) {
	var body bytes.Buffer
	v.Projects, v.CanExplore = true, true
	v.Section = "runs"
	if err := runTemplate.Execute(&body, v); err != nil {
		http.Error(w, "Unable to render run", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
	w.WriteHeader(status)
	_, _ = body.WriteTo(w)
}

func (e RunExplorer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v := runView{Title: "Run explorer", Project: e.Project, Source: r.URL.Query().Get("source")}
	if !e.EvaluationOnly && e.Workspaces && r.PathValue("project") == e.Project {
		_, err := e.Policy.Authorize(r.Context(), e.Project, project.Run)
		v.CanSessions = err == nil
	}
	fail := func(status int, message string) {
		if e.EvaluationOnly {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": http.StatusText(status)})
			return
		}
		v.Message = message
		renderRun(w, status, v)
	}
	if r.PathValue("project") != e.Project {
		fail(403, "Access to this project is required.")
		return
	}
	raw := r.PathValue("run")
	if raw == "" {
		raw = r.URL.Query().Get("run")
		if raw == "" {
			dir, status := readDirectory(w, r, e.Policy, e.Database, e.Project, "runs", r.URL.Query().Get("agent"), r.URL.Query().Get("cursor"))
			v.Directory = dir
			renderRun(w, status, v)
			return
		}
	}
	id, err := uuid.Parse(raw)
	after := r.URL.Query().Get("after")
	if err != nil || id == uuid.Nil || id.String() != raw || (after != "" && !spanCursor.MatchString(after)) {
		fail(400, "Enter a valid run ID or reopen the first page.")
		return
	}
	switch v.Source {
	case "", "runtime", "inference", "sandbox":
	default:
		fail(400, "Select a listed observation source.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	actor, ok := identity.Caller(ctx)
	if !ok {
		fail(401, "Sign in to open this run.")
		return
	}
	_, auth := e.Policy.Authorize(ctx, e.Project, project.Run)
	if auth != nil && !errors.Is(auth, project.ErrDenied) {
		fail(503, "Project access could not be checked.")
		return
	}
	db, err := routing.Open(ctx, e.Database, e.Project)
	if err != nil {
		fail(503, "The run store is unavailable.")
		return
	}
	defer db.Close(ctx)
	request := uuid.New()
	w.Header().Set("X-Request-ID", request.String())
	body, err := db.RunPage(ctx, id, actor, auth == nil, request, after)
	if err != nil || json.Unmarshal(body, &v) != nil {
		fail(503, "The run store is unavailable.")
		return
	}
	switch v.Result {
	case "read":
	case "denied":
		fail(403, "Access to this project is required.")
		return
	case "missing":
		fail(404, "This run is unavailable to this account.")
		return
	default:
		fail(503, "The run store is unavailable.")
		return
	}
	if e.EvaluationOnly {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(struct {
			Run        string `json:"run"`
			Evaluation any    `json:"evaluation"`
		}{id.String(), v.Evaluation})
		return
	}
	if session, err := uuid.Parse(v.SessionID); e.Workspaces && err == nil && session.String() == v.SessionID && session != uuid.Nil {
		v.WorkspaceURL = "/v1/projects/" + e.Project + "/workspaces/" + session.String()
	}
	if len(v.Observations) == 100 {
		q := url.Values{}
		q.Set("after", v.Observations[len(v.Observations)-1].SpanID)
		if v.Source != "" {
			q.Set("source", v.Source)
		}
		v.Next = "/projects/" + e.Project + "/runs/" + id.String() + "?" + q.Encode()
	}
	rows := v.Observations[:0]
	v.MaxDurationNS = 1
	for _, s := range v.Observations {
		if v.Source != "" && s.Source != v.Source {
			continue
		}
		start, a := strconv.ParseInt(s.StartTimeUnixNano, 10, 64)
		end, b := strconv.ParseInt(s.EndTimeUnixNano, 10, 64)
		if a != nil || b != nil || start <= 0 || end < start {
			fail(503, "Observation timing is unavailable.")
			return
		}
		s.DurationNS = end - start
		s.Duration = time.Duration(s.DurationNS).String()
		s.StartUTC, s.EndUTC = time.Unix(0, start).UTC().Format(time.RFC3339Nano), time.Unix(0, end).UTC().Format(time.RFC3339Nano)
		if s.DurationNS > v.MaxDurationNS {
			v.MaxDurationNS = s.DurationNS
		}
		rows = append(rows, s)
	}
	v.Observations = rows
	renderRun(w, 200, v)
}
