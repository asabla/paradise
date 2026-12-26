package routing

import (
	"context"
	"encoding/json"
)

// GateEvidence contains immutable identifiers from the trusted Job evaluator.
type GateEvidence struct {
	Comparison                                                                                               json.RawMessage
	Agent, Release, Worker                                                                                   string
	Revision                                                                                                 int64
	Policy, Image, Provenance, CandidateEvidence, BaselineEvidence, CandidateJob, BaselineJob, State, Reason string
}

func (s *Store) RecordGate(ctx context.Context, e GateEvidence) (string, error) {
	query := "SELECT paradise_gate.record($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)::text"
	args := []any{e.Agent, e.Release, e.Worker, e.Revision, e.Policy, e.Image, e.Provenance, e.CandidateEvidence, e.BaselineEvidence, e.CandidateJob, e.BaselineJob, e.State, e.Reason}
	if e.Comparison != nil {
		query = "SELECT paradise_gate.record_with_comparison($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)::text"
		args = append(args, e.Comparison)
	}
	var id string
	err := s.conn.QueryRow(ctx, query, args...).Scan(&id)
	return id, err
}
func (s *Store) ReviewGate(ctx context.Context, id, issuer, subject, action, reference string) error {
	_, err := s.conn.Exec(ctx, "SELECT paradise_gate.review($1,$2,$3,$4,$5)", id, issuer, subject, action, reference)
	return err
}
func (s *Store) PromoteGated(ctx context.Context, a, r, w string, revision int64, image, proof, decision string) (int64, error) {
	var next int64
	err := s.conn.QueryRow(ctx, "SELECT paradise_gate.promote($1,$2,$3,$4,$5,$6,$7)", a, r, w, revision, image, proof, decision).Scan(&next)
	return next, err
}

func (s *Store) GateComparison(ctx context.Context, agent, decision string) (json.RawMessage, error) {
	var body json.RawMessage
	err := s.conn.QueryRow(ctx, "SELECT coalesce(paradise_gate.candidate_comparison($1,$2),'null'::jsonb)", agent, decision).Scan(&body)
	return body, err
}
