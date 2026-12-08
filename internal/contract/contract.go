// Package contract validates deployment manifests without contacting a cluster.
package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

const APIVersion = "agents.paradise.dev/v1alpha1"

var profiles = map[string]string{
	"eve": "high-level", "claude-agent-sdk": "high-level", "deep-agents": "high-level",
	"langgraph": "orchestration", "google-adk": "orchestration", "microsoft-agent-framework": "orchestration",
	"openai-agents": "code-first", "pydantic-ai": "code-first", "ai-sdk": "code-first", "custom": "custom",
}

var (
	dnsName  = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)
	imageRef = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]+)?/[a-z0-9][a-z0-9._/-]*@sha256:[a-f0-9]{64}$`)
)

func Frameworks() map[string]string {
	out := make(map[string]string, len(profiles))
	for name, category := range profiles {
		out[name] = category
	}
	return out
}

type Manifest struct {
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Metadata   Metadata `json:"metadata"`
	Spec       Spec     `json:"spec"`
}

type Metadata struct {
	Name string `json:"name"`
}

type Spec struct {
	Framework string    `json:"framework"`
	Image     string    `json:"image"`
	Replicas  int       `json:"replicas"`
	Resources Resources `json:"resources"`
	Port      int       `json:"port"`
}

type Resources struct {
	CPUMillicores int `json:"cpuMillicores"`
	MemoryMiB     int `json:"memoryMiB"`
}

// Parse reads exactly one JSON manifest and rejects unknown fields.
func Parse(r io.Reader) (Manifest, error) {
	var m Manifest
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, fmt.Errorf("decode manifest: %w", err)
	}
	var extra json.RawMessage
	if err := d.Decode(&extra); err != io.EOF {
		return m, errors.New("manifest must contain exactly one JSON document")
	}
	return m, m.Validate()
}

func (m Manifest) Validate() error {
	if m.APIVersion != APIVersion || m.Kind != "Agent" {
		return errors.New("unsupported apiVersion or kind")
	}
	if !dnsName.MatchString(m.Metadata.Name) {
		return errors.New("name must be a lowercase DNS label, 1–40 characters")
	}
	s := m.Spec
	if _, ok := profiles[s.Framework]; !ok {
		return errors.New("unknown framework")
	}
	if !imageRef.MatchString(s.Image) {
		return errors.New("image must include a registry/repository and SHA-256 digest")
	}
	for _, field := range []struct {
		name            string
		value, min, max int
	}{
		{"replicas", s.Replicas, 1, 5},
		{"cpuMillicores", s.Resources.CPUMillicores, 100, 4000},
		{"memoryMiB", s.Resources.MemoryMiB, 128, 8192},
		{"port", s.Port, 1024, 65535},
	} {
		if field.value < field.min || field.value > field.max {
			return fmt.Errorf("%s must be an integer from %d to %d", field.name, field.min, field.max)
		}
	}
	return nil
}
