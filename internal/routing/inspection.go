package routing

import (
	"context"
	"encoding/json"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
)

func (s *Store) AllowedCapture(ctx context.Context) ([]string, error) {
	var labels []string
	err := s.conn.QueryRow(ctx, "SELECT paradise_trace.capture_labels()").Scan(&labels)
	return labels, err
}

func (s *Store) KeepSpan(ctx context.Context, b telemetry.Binding, actor identity.Principal, span telemetry.Span, category *string) (bool, error) {
	var keep bool
	err := s.conn.QueryRow(ctx, "SELECT paradise_trace.keep_span($1,$2,$3,$4,$5,$6::text::numeric,$7::text::numeric,$8)",
		b.RunID, actor.Issuer, actor.Subject, b.SpanID, b.Source, span.Start, span.End, category).Scan(&keep)
	return keep, err
}

func (s *Store) ReadTrace(ctx context.Context, run uuid.UUID, actor identity.Principal, authorized bool, request uuid.UUID, after string) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_trace.inspect($1,$2,$3,$4,$5,$6)", run, actor.Issuer, actor.Subject, authorized, request, after).Scan(&body)
	return body, err
}

func (s *Store) Annotate(ctx context.Context, run uuid.UUID, actor identity.Principal, expected int64, consent, allowRegression bool, verdict, reason *string) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_feedback.annotate($1,$2,$3,$4,$5,$6,$7,$8)", run, actor.Issuer, actor.Subject, expected, consent, allowRegression, verdict, reason).Scan(&body)
	return body, err
}

func (s *Store) Judgment(ctx context.Context, run uuid.UUID, actor identity.Principal, revision int64, model, weights string, ticket uuid.UUID, answer *string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_feedback.judge($1,$2,$3,$4,$5,$6,$7,$8)", run, actor.Issuer, actor.Subject, revision, model, weights, ticket, answer).Scan(&raw)
	return raw, err
}

// RunPage reads the retained trace and its consented evaluation in the same audited transaction.
func (s *Store) RunPage(ctx context.Context, run uuid.UUID, actor identity.Principal, authorized bool, request uuid.UUID, after string) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_feedback.run_page($1,$2,$3,$4,$5,$6)", run, actor.Issuer, actor.Subject, authorized, request, after).Scan(&body)
	return body, err
}
