// Package releasegate compares observations produced by the trusted offline evaluator.
package releasegate

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/evaljob"
	"github.com/google/uuid"
	strict "sigs.k8s.io/json"
)

const Version = "gates.paradise.dev/v1"

var digest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

type Policy struct {
	APIVersion       string   `json:"apiVersion"`
	BaselineBundle   string   `json:"baselineBundle"`
	Observer         string   `json:"observer"`
	CriticalCases    []string `json:"criticalCases"`
	MinPassBPS       *int     `json:"minPassBPS"`
	MaxRegressionBPS *int     `json:"maxRegressionBPS"`
	RequireReview    *bool    `json:"requireReview"`
}

func LoadPolicy(path string) (Policy, string, error) {
	var p Policy
	f, err := os.Open(path)
	if err != nil {
		return p, "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(raw) > 65536 {
		return p, "", errors.New("invalid policy size")
	}
	issues, err := strict.UnmarshalStrict(raw, &p)
	if err != nil || len(issues) != 0 {
		return p, "", errors.New("invalid or ambiguous gate policy")
	}
	return p, hash(raw), p.validate()
}
func (p Policy) validate() error {
	if p.APIVersion != Version || !digest.MatchString(p.BaselineBundle) || !contract.ValidImage(p.Observer) || p.CriticalCases == nil || p.MinPassBPS == nil || p.MaxRegressionBPS == nil || p.RequireReview == nil {
		return errors.New("incomplete gate policy")
	}
	for _, threshold := range []*int{p.MinPassBPS, p.MaxRegressionBPS} {
		if *threshold < 0 || *threshold > 10000 {
			return errors.New("basis points must be in [0,10000]")
		}
	}
	seen := map[string]bool{}
	for _, id := range p.CriticalCases {
		if id == "" || seen[id] {
			return errors.New("invalid critical cases")
		}
		seen[id] = true
	}
	return nil
}
func hash(raw []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) }

type Verdict struct {
	State             string `json:"state"`
	Reason            string `json:"reason"`
	CandidateEvidence string `json:"candidateEvidence"`
	BaselineEvidence  string `json:"baselineEvidence"`
	Cases             int    `json:"cases"`
	CandidatePassed   int    `json:"candidatePassed"`
	BaselinePassed    int    `json:"baselinePassed"`
}

func reportHash(r evaljob.Run) string { b, _ := json.Marshal(r); return hash(b) }
func complete(r evaljob.Run) bool {
	inputs := r.Results.Inputs
	id, err := uuid.Parse(r.JobUID)
	if err != nil || id == uuid.Nil || id.String() != r.JobUID || r.State != "completed" || r.Artifact.Image != inputs.Candidate || r.Artifact.Builder == "" || r.Artifact.PolicySigner == "" || !contract.ValidImage(inputs.Candidate) || !digest.MatchString(r.Artifact.ProvenanceDigest) || !digest.MatchString(inputs.BundleDigest) || !digest.MatchString(r.Results.ObservationsDigest) || inputs.EvaluatorKind != "code" || inputs.Cases < 1 || inputs.Cases > 1000 || len(r.Results.Cases) != inputs.Cases {
		return false
	}
	observed := map[int]bool{}
	for _, attempt := range r.Attempts {
		if attempt.Exit == 0 && attempt.PodUID != "" && attempt.CandidateImageID != "" && attempt.ObserverImageID != "" {
			observed[attempt.Index] = true
		}
	}
	cases := map[string]bool{}
	for i, c := range r.Results.Cases {
		if !observed[i] || c.Case == "" || cases[c.Case] || (c.Status != "pass" && c.Status != "fail") || c.Failure != "" || c.Judgment != nil || !digest.MatchString(c.OutputDigest) {
			return false
		}
		cases[c.Case] = true
	}
	return true
}
func Compare(p Policy, candidate, baseline evaljob.Run) (Verdict, error) {
	if err := p.validate(); err != nil {
		return Verdict{}, err
	}
	v := Verdict{State: "blocked", CandidateEvidence: reportHash(candidate), BaselineEvidence: reportHash(baseline)}
	if candidate.JobUID == baseline.JobUID || !complete(candidate) || !complete(baseline) {
		v.Reason = "incomplete_execution"
		return v, nil
	}
	c, b := candidate.Results.Inputs, baseline.Results.Inputs
	if b.BundleDigest != p.BaselineBundle || c.Dataset != b.Dataset || c.Rubric != b.Rubric || c.Evaluator != b.Evaluator || c.Model != b.Model || c.Environment != b.Environment || c.Cases != b.Cases {
		v.Reason = "incompatible_baseline"
		return v, nil
	}
	critical := map[string]bool{}
	for _, id := range p.CriticalCases {
		critical[id] = true
	}
	criticalFail := false
	v.Cases = c.Cases
	for i, result := range candidate.Results.Cases {
		other := baseline.Results.Cases[i]
		if result.Case != other.Case {
			v.Reason = "incompatible_baseline"
			return v, nil
		}
		if result.Status == "pass" {
			v.CandidatePassed++
		} else if critical[result.Case] {
			criticalFail = true
		}
		if other.Status == "pass" {
			v.BaselinePassed++
		}
		delete(critical, result.Case)
	}
	switch {
	case len(critical) > 0:
		v.Reason = "critical_case_missing"
	case criticalFail:
		v.Reason = "critical_case_failed"
	case v.CandidatePassed*10000 < *p.MinPassBPS*v.Cases:
		v.Reason = "below_hard_minimum"
	case (v.BaselinePassed-v.CandidatePassed)*10000 > *p.MaxRegressionBPS*v.Cases:
		v.State = "override_required"
		v.Reason = "baseline_regression"
	case *p.RequireReview:
		v.State = "review_required"
		v.Reason = "policy_requires_review"
	default:
		v.State = "eligible"
		v.Reason = "criteria_met"
	}
	return v, nil
}

// CaseComparison is a content-free exact-string score and its evidence.
type CaseComparison struct {
	Case            string `json:"case"`
	Expected        string `json:"expected"`
	CandidateOutput string `json:"candidateOutput"`
	BaselineOutput  string `json:"baselineOutput"`
	CandidatePassed bool   `json:"candidatePassed"`
	BaselinePassed  bool   `json:"baselinePassed"`
}

// CaseComparisons is called after Compare has verified the executions and
// their compatibility. A blocked but comparable evaluation can still explain
// its scores. An incomplete or incompatible execution has no comparison.
func (v Verdict) CaseComparisons(candidate, baseline evaljob.Run, expected []string) ([]CaseComparison, error) {
	out := []CaseComparison{}
	if v.Reason == "incomplete_execution" || v.Reason == "incompatible_baseline" {
		return out, nil
	}
	if v.Cases == 0 || len(expected) != v.Cases || len(candidate.Results.Cases) != v.Cases || len(baseline.Results.Cases) != v.Cases {
		return nil, errors.New("case evidence does not match the gate verdict")
	}
	for i, c := range candidate.Results.Cases {
		b := baseline.Results.Cases[i]
		label := c.Case
		if !displayCase.MatchString(label) {
			label = fmt.Sprintf("Case %d", i+1)
		}
		out = append(out, CaseComparison{label, expected[i], c.OutputDigest, b.OutputDigest, c.Status == "pass", b.Status == "pass"})
	}
	return out, nil
}

var displayCase = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
