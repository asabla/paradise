// Package evaluation defines the portable v1 evaluation input bundle and receipt.
package evaluation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	strict "sigs.k8s.io/json"
)

const Version = "evaluations.paradise.dev/v1"
const maxBundle = 16 << 20

type Case struct {
	ID       string          `json:"id"`
	Input    json.RawMessage `json:"input"`
	Expected json.RawMessage `json:"expected"`
}
type Dataset struct {
	Version string `json:"version"`
	Cases   []Case `json:"cases"`
}
type Component struct {
	Version    string          `json:"version"`
	Definition json.RawMessage `json:"definition"`
}
type Evaluator struct {
	Version    string          `json:"version"`
	Kind       string          `json:"kind"`
	Definition json.RawMessage `json:"definition"`
}

// Retain each input's exact JSON bytes so a receipt can identify precisely
// what the runner read without publishing the case content or model settings.
type bundle struct {
	APIVersion  string          `json:"apiVersion"`
	Candidate   string          `json:"candidate"`
	Dataset     json.RawMessage `json:"dataset"`
	Rubric      json.RawMessage `json:"rubric"`
	Evaluator   json.RawMessage `json:"evaluator"`
	Model       json.RawMessage `json:"model"`
	Environment json.RawMessage `json:"environment"`
}
type InputRevision struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}
type Receipt struct {
	APIVersion    string        `json:"apiVersion"`
	BundleDigest  string        `json:"bundleDigest"`
	Candidate     string        `json:"candidate"`
	Dataset       InputRevision `json:"dataset"`
	Rubric        InputRevision `json:"rubric"`
	Evaluator     InputRevision `json:"evaluator"`
	Model         InputRevision `json:"model"`
	Environment   InputRevision `json:"environment"`
	Cases         int           `json:"cases"`
	EvaluatorKind string        `json:"evaluatorKind"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func decode(data []byte, dst any) error {
	problems, err := strict.UnmarshalStrict(data, dst)
	if err != nil || len(problems) != 0 {
		return errors.New("invalid or ambiguous evaluation input")
	}
	return nil
}

func component(data json.RawMessage) (InputRevision, error) {
	var c Component
	if decode(data, &c) != nil || strings.TrimSpace(c.Version) == "" || len(c.Definition) == 0 || bytes.Equal(c.Definition, []byte("null")) {
		return InputRevision{}, errors.New("version and definition are required")
	}
	return InputRevision{c.Version, digest(data)}, nil
}

var pinned = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]+)?/[a-z0-9]+([._-]+[a-z0-9]+)*(/[a-z0-9]+([._-]+[a-z0-9]+)*)*@sha256:[a-f0-9]{64}$`)

// Inspect reads a complete local bundle. Its digest covers the exact file
// bytes including whitespace. The individual digests cover each JSON value.
func Inspect(r io.Reader) (Receipt, error) {
	p, err := parseInputs(r)
	if err != nil {
		return Receipt{}, err
	}
	return p.receipt, nil
}

type inputs struct {
	receipt     Receipt
	dataset     Dataset
	evaluator   Evaluator
	rubric      json.RawMessage
	environment json.RawMessage
}

func readDocument(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBundle+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBundle {
		return nil, errors.New("evaluation document exceeds 16 MiB")
	}
	// RawMessage fields preserve nested values. Inspect the complete JSON object
	// once to catch duplicate keys inside even framework-specific definitions.
	var tree map[string]any
	if problems, err := strict.UnmarshalStrict(data, &tree, strict.DisallowDuplicateFields); err != nil || len(problems) > 0 {
		return nil, errors.New("invalid or ambiguous evaluation JSON")
	}
	return data, nil
}

func parseInputs(r io.Reader) (*inputs, error) {
	data, err := readDocument(r)
	if err != nil {
		return nil, err
	}
	var b bundle
	if decode(data, &b) != nil || b.APIVersion != Version || !pinned.MatchString(b.Candidate) {
		return nil, errors.New("expected a v1 evaluation bundle and a digest-pinned candidate")
	}
	var dataset Dataset
	if decode(b.Dataset, &dataset) != nil || strings.TrimSpace(dataset.Version) == "" || len(dataset.Cases) == 0 {
		return nil, errors.New("expected a versioned nonempty dataset")
	}
	ids := make(map[string]bool, len(dataset.Cases))
	for _, c := range dataset.Cases {
		if strings.TrimSpace(c.ID) == "" || ids[c.ID] || len(c.Input) == 0 || len(c.Expected) == 0 {
			return nil, errors.New("each case needs a unique ID, input and expected behavior")
		}
		ids[c.ID] = true
	}
	var e Evaluator
	if decode(b.Evaluator, &e) != nil || strings.TrimSpace(e.Version) == "" || len(e.Definition) == 0 || bytes.Equal(e.Definition, []byte("null")) {
		return nil, errors.New("evaluator version and definition are required")
	}
	switch e.Kind {
	case "code", "human", "model":
	default:
		return nil, errors.New("unsupported evaluator kind")
	}
	receipt := Receipt{APIVersion: Version, BundleDigest: digest(data), Candidate: b.Candidate, Dataset: InputRevision{dataset.Version, digest(b.Dataset)}, Evaluator: InputRevision{e.Version, digest(b.Evaluator)}, Cases: len(dataset.Cases), EvaluatorKind: e.Kind}
	for _, part := range []struct {
		name string
		data json.RawMessage
		out  *InputRevision
	}{
		{"rubric", b.Rubric, &receipt.Rubric}, {"model", b.Model, &receipt.Model}, {"environment", b.Environment, &receipt.Environment},
	} {
		rev, err := component(part.data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part.name, err)
		}
		*part.out = rev
	}
	return &inputs{receipt: receipt, dataset: dataset, evaluator: e, rubric: b.Rubric, environment: b.Environment}, nil
}
