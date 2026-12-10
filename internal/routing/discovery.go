package routing

import (
	"context"
	"encoding/json"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
)

// RetainedDirectory uses the restricted reader's audited, owner-scoped view.
func (s *Store) RetainedDirectory(ctx context.Context, actor identity.Principal, allowed bool, request uuid.UUID, kind string, before *time.Time, run, agent *uuid.UUID) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_trace.discover($1,$2,$3,$4,$5,$6,$7,$8)", actor.Issuer, actor.Subject, allowed, request, kind, before, run, agent).Scan(&body)
	return body, err
}
