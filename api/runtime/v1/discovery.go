// Package v1 describes the versioned discovery document served by a Paradise runtime.
package v1

import (
	"errors"
	"fmt"
	"io"

	strictjson "sigs.k8s.io/json"
)

const ProtocolVersion = "paradise.runtime/v1"
const DiscoveryPath = "/runtime/v1/capabilities"

type Profile struct {
	Name            string `json:"name"`
	Streaming       bool   `json:"streaming,omitempty"`
	Cancellation    bool   `json:"cancellation,omitempty"`
	Approvals       bool   `json:"approvals,omitempty"`
	Persistence     string `json:"persistence"`
	RestartRecovery bool   `json:"restartRecovery,omitempty"`
}

type Description struct {
	ProtocolVersion string    `json:"protocolVersion"`
	Profiles        []Profile `json:"profiles"`
}

// Decode accepts additive optional fields. A duplicate field, unsupported
// version or ambiguous profile invalidates the entire advertisement.
func Decode(in io.Reader) (Description, error) {
	const size = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(in, size+1))
	if err != nil {
		return Description{}, err
	}
	if len(raw) > size {
		return Description{}, errors.New("runtime discovery exceeds 64 KiB")
	}
	var d Description
	problems, err := strictjson.UnmarshalStrict(raw, &d, strictjson.DisallowDuplicateFields)
	if err != nil {
		return Description{}, err
	}
	if len(problems) > 0 {
		return Description{}, errors.Join(problems...)
	}
	if d.ProtocolVersion != ProtocolVersion || d.Profiles == nil {
		return Description{}, errors.New("unsupported runtime version or missing profiles")
	}
	seen := map[string]bool{}
	for _, p := range d.Profiles {
		if p.Name != "service" && p.Name != "job" && p.Name != "session" {
			return Description{}, fmt.Errorf("unknown runtime profile %q", p.Name)
		}
		if seen[p.Name] {
			return Description{}, fmt.Errorf("duplicate runtime profile %q", p.Name)
		}
		seen[p.Name] = true
		if p.Persistence != "none" && p.Persistence != "process" && p.Persistence != "checkpoint" {
			return Description{}, fmt.Errorf("unknown persistence for profile %q", p.Name)
		}
		if p.RestartRecovery && p.Persistence != "checkpoint" {
			return Description{}, fmt.Errorf("restart recovery requires checkpoint persistence for profile %q", p.Name)
		}
	}
	return d, nil
}
