package routing

import (
	"context"
	"encoding/json"

	"github.com/asabla/paradise/internal/identity"
)

func (s *Store) PromotionOptions(ctx context.Context, agent string) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT coalesce(paradise_gate.promotion_options($1),'null'::jsonb)", agent).Scan(&body)
	return body, err
}
func (s *Store) PromoteCandidate(ctx context.Context, agent, release, worker string, revision int64, image, proof, decision string, actor identity.Principal) (int64, error) {
	var applied int64
	err := s.conn.QueryRow(ctx, "SELECT paradise_gate.promote_candidate($1,$2,$3,$4,$5,$6,$7,$8,$9)", agent, release, worker, revision, image, proof, decision, actor.Issuer, actor.Subject).Scan(&applied)
	return applied, err
}
