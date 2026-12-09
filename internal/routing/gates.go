package routing

import "context"

// GateEvidence contains immutable identifiers from the trusted Job evaluator.
type GateEvidence struct {
	Agent, Release, Worker                                                                                   string
	Revision                                                                                                 int64
	Policy, Image, Provenance, CandidateEvidence, BaselineEvidence, CandidateJob, BaselineJob, State, Reason string
}

func (s *Store) RecordGate(ctx context.Context, e GateEvidence) (string, error) {
	var id string
	err := s.conn.QueryRow(ctx, "SELECT paradise_gate.record($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)::text", e.Agent, e.Release, e.Worker, e.Revision, e.Policy, e.Image, e.Provenance, e.CandidateEvidence, e.BaselineEvidence, e.CandidateJob, e.BaselineJob, e.State, e.Reason).Scan(&id)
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
