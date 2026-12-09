package evaluation

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReplayEvidence(t *testing.T) {
	bundle, err := os.ReadFile("../../../examples/evaluation/weekday.json")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := os.ReadFile("../../../examples/evaluation/weekday-observations.json")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Replay(bytes.NewReader(bundle), bytes.NewReader(sample))
	if err != nil || len(report.Cases) != 2 || report.Cases[0].Status != "pass" || report.Cases[1].Status != "fail" {
		t.Fatal("unexpected fixed results", report, err)
	}
	for _, kind := range []string{"code", "human", "model"} {
		t.Run(kind, func(t *testing.T) {
			source := strings.Replace(string(bundle), `"kind": "code"`, `"kind": "`+kind+`"`, 1)
			id := digest([]byte(source))
			data := json.RawMessage(`"Monday"`)
			run := func(obs Observations) (Results, error) {
				b, err := json.Marshal(obs)
				if err != nil {
					t.Fatal(err)
				}
				return Replay(strings.NewReader(source), bytes.NewReader(b))
			}
			obs := Observations{APIVersion: Version, BundleDigest: id, Cases: []Observation{{Case: "friday", Failure: "evaluator_error"}}}
			out, err := run(obs)
			if err != nil || out.Cases[0].Status != "unknown" || out.Cases[1].Status != "error" || out.Cases[1].Failure != "evaluator_error" {
				t.Fatal(out, err)
			}
			obs.Cases[0] = Observation{Case: "monday", Output: data}
			out, err = run(obs)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "code" && out.Cases[0].Status != "pass" || kind != "code" && out.Cases[0].Status != "unknown" {
				t.Fatal(out)
			}
			j := Judgment{Source: "fixture-review", BundleDigest: id, Case: "monday", OutputDigest: digest(data), EvidenceDigest: digest([]byte("fixture report")), Verdict: "pass"}
			obs.Cases[0].Judgment = &j
			out, err = run(obs)
			if kind == "code" {
				if err == nil {
					t.Fatal("external verdict accepted as computed")
				}
				return
			}
			if err != nil || out.Cases[0].Status != "pass" || out.Cases[0].Judgment.EvidenceDigest != j.EvidenceDigest {
				t.Fatal(out, err)
			}
			for _, change := range []func(*Judgment){
				func(x *Judgment) { x.Case = "friday" }, func(x *Judgment) { x.OutputDigest = digest([]byte("different")) },
				func(x *Judgment) { x.BundleDigest = digest([]byte("other bundle")) }, func(x *Judgment) { x.Source = "" },
				func(x *Judgment) { x.EvidenceDigest = "" }, func(x *Judgment) { x.Verdict = "unchecked" },
			} {
				wrong := j
				change(&wrong)
				obs.Cases[0].Judgment = &wrong
				if _, err := run(obs); err == nil {
					t.Fatal("accepted invalid judgment")
				}
			}
		})
	}
}
