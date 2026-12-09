package evaluation

import (
	"encoding/json"
	"errors"
	"io"
)

// ExecutionInput is the input-only view of a single indexed evaluation case.
// Expectations and rubric definitions are never sent to the candidate.
type ExecutionInput struct {
	ID          string
	Input       json.RawMessage
	ResultField string
}

func ExecutionInputs(bundle io.Reader) (Receipt, []ExecutionInput, error) {
	p, err := parseInputs(bundle)
	if err != nil {
		return Receipt{}, nil, err
	}
	var env struct {
		Definition struct {
			ResultField string `json:"resultField"`
		} `json:"definition"`
	}
	if err := json.Unmarshal(p.environment, &env); err != nil || len(env.Definition.ResultField) > 128 {
		return Receipt{}, nil, errors.New("invalid execution environment")
	}
	inputs := make([]ExecutionInput, 0, len(p.dataset.Cases))
	for _, entry := range p.dataset.Cases {
		inputs = append(inputs, ExecutionInput{entry.ID, entry.Input, env.Definition.ResultField})
	}
	return p.receipt, inputs, nil
}
