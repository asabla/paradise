package routing

import (
	"context"
	"errors"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/jackc/pgx/v5"
)

var ErrRunNotFound = errors.New("run binding unavailable")

// TraceBinding uses a separate login with only access to the owner-scoped lookup.
func TraceBinding(ctx context.Context, file, project, run string, caller identity.Principal) (telemetry.Binding, error) {
	c, err := connect(ctx, file)
	if err != nil {
		return telemetry.Binding{}, err
	}
	defer c.Close(ctx)
	b := telemetry.Binding{RunID: run}
	err = c.QueryRow(ctx, `SELECT project_name,agent_uid::text,release_uid::text,session_uid::text,trace_id,root_span
 FROM paradise_trace.lookup_run($1,$2,$3)`, run, caller.Issuer, caller.Subject).Scan(&b.Project, &b.AgentUID, &b.ReleaseUID, &b.SessionID, &b.TraceID, &b.SpanID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && b.Project != project) {
		return telemetry.Binding{}, ErrRunNotFound
	}
	return b, err
}
