package routing

import (
	"context"
	"errors"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/projectdb"
	"github.com/jackc/pgx/v5"
)

var ErrRunNotFound = errors.New("run binding unavailable")

// RecordRun commits the original run only when the observed route still matches the project database.
func (s *Store) RecordRun(ctx context.Context, agent, session, pod, instance, run string, caller identity.Principal) error {
	_, err := s.conn.Exec(ctx, "SELECT paradise_trace.record_run($1,$2,$3,$4,$5,$6,$7)", agent, session, pod, instance, run, caller.Issuer, caller.Subject)
	return err
}

// TraceBinding uses a separate login with only access to the owner-scoped lookup.
func TraceBinding(ctx context.Context, file, project, run string, caller identity.Principal) (telemetry.Binding, error) {
	c, err := projectdb.Connect(ctx, file)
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

func (s *Store) ActivePin(ctx context.Context, agent, session string) (release, worker, pod, incarnation string, err error) {
	err = s.conn.QueryRow(ctx, "SELECT release_id::text,worker_id::text,pod_id::text,incarnation FROM paradise_trace.active_pin($1,$2)", agent, session).Scan(&release, &worker, &pod, &incarnation)
	return
}
