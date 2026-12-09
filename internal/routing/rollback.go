package routing

import (
	"context"
	"encoding/json"
	"github.com/asabla/paradise/internal/identity"
)

func (s *Store) RollbackOptions(ctx context.Context, agent string) (json.RawMessage, error) {
	var value json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT paradise_gate.rollback_options($1)", agent).Scan(&value)
	if len(value) == 0 && err == nil {
		value = json.RawMessage("null")
	}
	return value, err
}

func (s *Store) Rollback(ctx context.Context, agent, release, worker string, revision int64, image, proof, decision string, actor identity.Principal) (int64, error) {
	var applied int64
	err := s.conn.QueryRow(ctx, "SELECT paradise_gate.rollback($1,$2,$3,$4,$5,$6,$7,$8,$9)", agent, release, worker, revision, image, proof, decision, actor.Issuer, actor.Subject).Scan(&applied)
	return applied, err
}
