package portal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
)

type retainedEntry struct {
	RunID, SessionID, AgentUID, ReleaseUID string
	LastSeen                               time.Time
}

func (e retainedEntry) SeenUTC() string { return e.LastSeen.UTC().Format("2006-01-02 15:04:05 UTC") }

type retainedDirectory struct {
	Items                 []retainedEntry
	Result, Next, Message string
	Enabled               bool
}

func readDirectory(w http.ResponseWriter, r *http.Request, policy *project.Policy, database, projectName, kind string) (retainedDirectory, int) {
	result := retainedDirectory{Enabled: true}
	fail := func(status int, msg string) (retainedDirectory, int) { result.Message = msg; return result, status }
	var before *time.Time
	var run *uuid.UUID
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		timeText, idText, ok := strings.Cut(cursor, "|")
		t, terr := time.Parse(time.RFC3339Nano, timeText)
		id, ierr := uuid.Parse(idText)
		if !ok || terr != nil || ierr != nil || id == uuid.Nil || id.String() != idText {
			return fail(400, "Invalid continuation. Reopen the first page.")
		}
		before, run = &t, &id
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	actor, ok := identity.Caller(ctx)
	if !ok {
		return fail(401, "Sign in to open retained records.")
	}
	_, auth := policy.Authorize(ctx, projectName, project.Run)
	if auth != nil && !errors.Is(auth, project.ErrDenied) {
		return fail(503, "Project access could not be checked.")
	}
	db, err := routing.Open(ctx, database, projectName)
	if err != nil {
		return fail(503, "Retained records are unavailable.")
	}
	defer db.Close(ctx)
	request := uuid.New()
	w.Header().Set("X-Request-ID", request.String())
	body, err := db.RetainedDirectory(ctx, actor, auth == nil, request, kind, before, run)
	if err != nil || json.Unmarshal(body, &result) != nil {
		return fail(503, "Retained records are unavailable. Check the configured reader and discovery migration.")
	}
	if result.Result == "denied" || auth != nil {
		result.Items = nil
		return fail(403, "Access to this project is required.")
	}
	if result.Result != "read" || len(result.Items) > 26 {
		result.Items = nil
		return fail(503, "Retained records are unavailable.")
	}
	for _, item := range result.Items {
		for _, text := range []string{item.RunID, item.SessionID, item.AgentUID, item.ReleaseUID} {
			id, err := uuid.Parse(text)
			if err != nil || id == uuid.Nil || id.String() != text {
				result.Items = nil
				return fail(503, "Retained record identity is unavailable.")
			}
		}
		if item.LastSeen.IsZero() {
			result.Items = nil
			return fail(503, "Retained observation time is unavailable.")
		}
	}
	if len(result.Items) == 26 {
		result.Items = result.Items[:25]
		last := result.Items[24]
		q := url.Values{}
		q.Set("cursor", last.LastSeen.UTC().Format(time.RFC3339Nano)+"|"+last.RunID)
		result.Next = "?" + q.Encode()
	}
	return result, 200
}
