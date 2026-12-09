package evaluation

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Judgment carries an imported human or model decision. Its publisher must
// establish the attribution independently before using it in a release gate.
type Judgment struct {
	Source         string `json:"source"`
	BundleDigest   string `json:"bundleDigest"`
	Case           string `json:"case"`
	OutputDigest   string `json:"outputDigest"`
	EvidenceDigest string `json:"evidenceDigest"`
	Verdict        string `json:"verdict"`
}
type Observation struct {
	Case     string          `json:"case"`
	Output   json.RawMessage `json:"output,omitempty"`
	Failure  string          `json:"failure,omitempty"`
	Judgment *Judgment       `json:"judgment,omitempty"`
}
type Observations struct {
	APIVersion   string        `json:"apiVersion"`
	BundleDigest string        `json:"bundleDigest"`
	Cases        []Observation `json:"cases"`
}
type CaseResult struct {
	Case         string    `json:"case"`
	Status       string    `json:"status"`
	OutputDigest string    `json:"outputDigest,omitempty"`
	Failure      string    `json:"failure,omitempty"`
	Judgment     *Judgment `json:"judgment,omitempty"`
}
type Results struct {
	Inputs             Receipt      `json:"inputs"`
	ObservationsDigest string       `json:"observationsDigest"`
	Cases              []CaseResult `json:"cases"`
}

var evidenceDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func Replay(bundle, observations io.Reader) (Results, error) {
	p, err := parseInputs(bundle)
	if err != nil {
		return Results{}, err
	}
	data, err := readDocument(observations)
	if err != nil {
		return Results{}, err
	}
	var obs Observations
	if decode(data, &obs) != nil || obs.APIVersion != Version || obs.BundleDigest != p.receipt.BundleDigest || obs.Cases == nil {
		return Results{}, errors.New("expected observations for the exact evaluation bundle")
	}
	if p.evaluator.Kind == "code" {
		var rule Component
		var rubric struct {
			Comparison string `json:"comparison"`
		}
		var evaluator struct {
			Operation string `json:"operation"`
		}
		if decode(p.rubric, &rule) != nil || decode(rule.Definition, &rubric) != nil || rubric.Comparison != "exact-string" || decode(p.evaluator.Definition, &evaluator) != nil || evaluator.Operation != "string-equality" {
			return Results{}, errors.New("unsupported deterministic rubric or evaluator")
		}
	}
	byID := make(map[string]Observation, len(obs.Cases))
	for _, o := range obs.Cases {
		if _, ok := byID[o.Case]; ok {
			return Results{}, errors.New("duplicate observation")
		}
		byID[o.Case] = o
	}
	out := Results{Inputs: p.receipt, ObservationsDigest: digest(data), Cases: make([]CaseResult, 0, len(p.dataset.Cases))}
	for _, c := range p.dataset.Cases {
		result, err := p.evaluate(c, byID[c.ID])
		if err != nil {
			return Results{}, fmt.Errorf("case %q: %w", c.ID, err)
		}
		out.Cases = append(out.Cases, result)
		delete(byID, c.ID)
	}
	if len(byID) != 0 {
		return Results{}, errors.New("observation refers to an unknown case")
	}
	return out, nil
}

func (p *inputs) evaluate(c Case, o Observation) (CaseResult, error) {
	result := CaseResult{Case: c.ID, Status: "unknown"}
	var expected *string
	if p.evaluator.Kind == "code" && (json.Unmarshal(c.Expected, &expected) != nil || expected == nil) {
		return result, errors.New("exact-string rubric requires an expected string")
	}
	if len(o.Output) > 0 {
		result.OutputDigest = digest(o.Output)
	}
	if o.Failure != "" {
		if o.Judgment != nil || (o.Failure != "candidate_error" && o.Failure != "evaluator_error") || (o.Failure == "candidate_error" && result.OutputDigest != "") {
			return result, errors.New("invalid execution failure evidence")
		}
		result.Status = "error"
		result.Failure = o.Failure
		return result, nil
	}
	if p.evaluator.Kind == "code" {
		if o.Judgment != nil {
			return result, errors.New("deterministic evidence cannot contain an external judgment")
		}
		if result.OutputDigest == "" {
			return result, nil
		}
		var answer *string
		result.Status = "fail"
		if json.Unmarshal(o.Output, &answer) == nil && answer != nil && *answer == *expected {
			result.Status = "pass"
		}
		return result, nil
	}
	if j := o.Judgment; j != nil {
		if strings.TrimSpace(j.Source) == "" || !evidenceDigest.MatchString(j.EvidenceDigest) || result.OutputDigest == "" || j.OutputDigest != result.OutputDigest || j.BundleDigest != p.receipt.BundleDigest || j.Case != c.ID || (j.Verdict != "pass" && j.Verdict != "fail") {
			return result, errors.New("judgment is missing evidence or refers to different inputs")
		}
		result.Judgment = j
		result.Status = j.Verdict
	}
	return result, nil
}
