package evaluation

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestBundleIdentity(t *testing.T) {
	data, err := os.ReadFile("../../../examples/evaluation/weekday.json")
	if err != nil {
		t.Fatal(err)
	}
	original, err := Inspect(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if original.BundleDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(data)) || original.Cases != 2 || original.EvaluatorKind != "code" {
		t.Fatal(original)
	}
	repeat, err := Inspect(bytes.NewReader(data))
	if err != nil || repeat != original {
		t.Fatal("receipt differs on replay")
	}
	changed, err := Inspect(strings.NewReader(strings.Replace(string(data), "Monday", "Lundi", 1)))
	if err != nil || changed.Dataset.Digest == original.Dataset.Digest || changed.BundleDigest == original.BundleDigest || changed.Rubric != original.Rubric {
		t.Fatal("case edit was not attributed to the dataset")
	}
	for name, invalid := range map[string]string{
		"ambiguous definition": strings.Replace(string(data), `"locale": "en"`, `"locale":"de","locale":"en"`, 1),
		"unknown property":     strings.Replace(string(data), `"candidate":`, `"unexpected":false,"candidate":`, 1),
		"duplicate case":       strings.Replace(string(data), `"friday"`, `"monday"`, 1),
		"missing expected":     strings.Replace(string(data), `, "expected": "Monday"`, "", 1),
		"floating reference":   strings.Replace(string(data), "@sha256:", ":", 1),
		"unknown evaluator":    strings.Replace(string(data), `"kind": "code"`, `"kind":"unverified"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Inspect(strings.NewReader(invalid)); err == nil {
				t.Fatal("accepted invalid bundle")
			}
		})
	}
	for _, kind := range []string{"human", "model"} {
		changed, err := Inspect(strings.NewReader(strings.Replace(string(data), `"kind": "code"`, `"kind":"`+kind+`"`, 1)))
		if err != nil || changed.EvaluatorKind != kind || changed.Evaluator == original.Evaluator {
			t.Fatalf("invalid %s evaluator receipt", kind)
		}
	}
}
