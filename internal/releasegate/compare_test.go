package releasegate

import (
	e "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/evaljob"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestDecisionTable(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	image := "registry.invalid/worker@" + digest
	makeRun := func() evaljob.Run {
		inputs := e.Receipt{BundleDigest: digest, Candidate: image, Cases: 3, EvaluatorKind: "code"}
		cases := []e.CaseResult{}
		var attempts []evaljob.CaseEvidence
		for i, name := range []string{"critical", "a", "b"} {
			cases = append(cases, e.CaseResult{Case: name, Status: "pass", OutputDigest: digest})
			attempts = append(attempts, evaljob.CaseEvidence{Index: i, PodUID: uuid.NewString(), CandidateImageID: image, ObserverImageID: image})
		}
		return evaljob.Run{JobUID: uuid.NewString(), State: "completed", Artifact: admission.Evidence{Image: image, ProvenanceDigest: digest, Builder: "builder", PolicySigner: "signer"}, Attempts: attempts, Results: e.Results{Inputs: inputs, ObservationsDigest: digest, Cases: cases}}
	}
	for _, test := range []struct {
		name, state, reason string
		edit                func(*Policy, *evaljob.Run, *evaljob.Run)
	}{
		{"pass", "eligible", "criteria_met", func(*Policy, *evaljob.Run, *evaljob.Run) {}},
		{"human gate", "review_required", "policy_requires_review", func(p *Policy, c, b *evaljob.Run) { *p.RequireReview = true }},
		{"soft regression", "override_required", "baseline_regression", func(p *Policy, c, b *evaljob.Run) { c.Results.Cases[1].Status = "fail" }},
		{"boundary", "eligible", "criteria_met", func(p *Policy, c, b *evaljob.Run) { *p.MaxRegressionBPS = 3334; c.Results.Cases[1].Status = "fail" }},
		{"critical", "blocked", "critical_case_failed", func(p *Policy, c, b *evaljob.Run) { c.Results.Cases[0].Status = "fail" }},
		{"minimum", "blocked", "below_hard_minimum", func(p *Policy, c, b *evaljob.Run) { *p.MinPassBPS = 6667; c.Results.Cases[1].Status = "fail" }},
		{"unconfigured case", "blocked", "critical_case_missing", func(p *Policy, c, b *evaljob.Run) { p.CriticalCases = []string{"absent"} }},
		{"failed baseline", "blocked", "incomplete_execution", func(p *Policy, c, b *evaljob.Run) { b.State = "failed" }},
		{"same job", "blocked", "incomplete_execution", func(p *Policy, c, b *evaljob.Run) { b.JobUID = c.JobUID }},
		{"missing pod", "blocked", "incomplete_execution", func(p *Policy, c, b *evaljob.Run) { c.Attempts = c.Attempts[:2] }},
		{"case error", "blocked", "incomplete_execution", func(p *Policy, c, b *evaljob.Run) { c.Results.Cases[1].Status = "error" }},
		{"dataset", "blocked", "incompatible_baseline", func(p *Policy, c, b *evaljob.Run) { c.Results.Inputs.Dataset.Version = "other" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			minimum, drop, review := 5000, 3333, false
			p := Policy{Version, digest, image, []string{"critical"}, &minimum, &drop, &review}
			c, b := makeRun(), makeRun()
			test.edit(&p, &c, &b)
			got, err := Compare(p, c, b)
			if err != nil || got.State != test.state || got.Reason != test.reason {
				t.Fatalf("got %s/%s: %v", got.State, got.Reason, err)
			}
		})
	}
}
