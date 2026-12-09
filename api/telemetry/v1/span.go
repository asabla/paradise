// Package telemetry constructs content-free OTLP spans from platform-bound identities.
package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"

	"github.com/google/uuid"
	strict "sigs.k8s.io/json"
)

const Version = "paradise.telemetry/v1"

type Link struct {
	TraceID string `json:"traceId"`
	SpanID  string `json:"spanId"`
}

// Binding comes from a trusted platform caller after authorization. Adapter
// input must never be decoded into this type. Links are authorized by that caller.
type Binding struct {
	Project, AgentUID, ReleaseUID, RunID, SessionID string
	Source, TraceID, SpanID, ParentSpanID           string
	Links                                           []Link
}

// Observation contains the bounded operation interval reported by a trusted instrument.
type Observation struct {
	Outcome   string            `json:"outcome,omitempty"`
	Operation string            `json:"operation"`
	Start     string            `json:"startTimeUnixNano"`
	End       string            `json:"endTimeUnixNano"`
	Claims    map[string]string `json:"claims,omitempty"`
}

// Digest binds the canonical observation, including the project and run claims.
func (o Observation) Digest() string {
	data, _ := json.Marshal(o)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type Value struct {
	String string `json:"stringValue"`
}
type Attribute struct {
	Key   string `json:"key"`
	Value Value  `json:"value"`
}
type Span struct {
	Name         string      `json:"name"`
	Kind         int         `json:"kind"`
	TraceID      string      `json:"traceId"`
	SpanID       string      `json:"spanId"`
	ParentSpanID string      `json:"parentSpanId,omitempty"`
	Start        string      `json:"startTimeUnixNano"`
	End          string      `json:"endTimeUnixNano"`
	Attributes   []Attribute `json:"attributes"`
	Links        []Link      `json:"links,omitempty"`
}

var projectName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

func uuidID(s string) bool {
	v, e := uuid.Parse(s)
	return e == nil && v != uuid.Nil && v.String() == s
}
func hexID(s string, size int) bool {
	if len(s) != size {
		return false
	}
	nonzero := false
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
		if c != '0' {
			nonzero = true
		}
	}
	return nonzero
}

// BindSpan rejects unknown fields, content and conflicting attribution before
// constructing a span. Completing a span does not declare a run terminal.
func BindSpan(b Binding, data []byte) (Span, error) {
	if !projectName.MatchString(b.Project) || !uuidID(b.AgentUID) || !uuidID(b.ReleaseUID) || !uuidID(b.RunID) || (b.SessionID != "" && !uuidID(b.SessionID)) || !hexID(b.TraceID, 32) || !hexID(b.SpanID, 16) || (b.ParentSpanID != "" && (!hexID(b.ParentSpanID, 16) || b.ParentSpanID == b.SpanID)) {
		return Span{}, errors.New("invalid platform trace binding")
	}
	for _, link := range b.Links {
		if !hexID(link.TraceID, 32) || !hexID(link.SpanID, 16) || (link.TraceID == b.TraceID && link.SpanID == b.SpanID) {
			return Span{}, errors.New("invalid platform span link")
		}
	}
	var o Observation
	if len(data) > 8192 {
		return Span{}, errors.New("observation exceeds 8 KiB")
	}
	if issues, err := strict.UnmarshalStrict(data, &o); err != nil || len(issues) != 0 {
		return Span{}, errors.New("unsupported observation field or value")
	}
	start, e1 := strconv.ParseUint(o.Start, 10, 64)
	end, e2 := strconv.ParseUint(o.End, 10, 64)
	if e1 != nil || e2 != nil || start == 0 || end < start {
		return Span{}, errors.New("invalid span interval")
	}
	// Keep the vocabulary finite. Only GenAI operations get a GenAI attribute.
	kind := 1
	switch {
	case b.Source == "runtime" && o.Operation == "invoke_agent":
		kind = 2
	case b.Source == "inference" && o.Operation == "chat":
		kind = 3
	case b.Source == "sandbox" && o.Operation == "execute_tool":
		kind = 3
	default:
		return Span{}, errors.New("unsupported operation for the bound source")
	}
	attributes := []Attribute{
		{"paradise.telemetry.version", Value{Version}},
		{"paradise.project.name", Value{b.Project}},
		{"paradise.agent.uid", Value{b.AgentUID}},
		{"paradise.release.uid", Value{b.ReleaseUID}},
		{"paradise.run.id", Value{b.RunID}},
		{"paradise.span.source", Value{b.Source}},
		{"gen_ai.operation.name", Value{o.Operation}},
	}
	if b.SessionID != "" {
		attributes = append(attributes, Attribute{"paradise.session.id", Value{b.SessionID}})
	}
	if o.Outcome != "" {
		switch o.Outcome {
		case "succeeded", "failed", "cancelled":
			attributes = append(attributes, Attribute{"paradise.operation.outcome", Value{o.Outcome}})
		default:
			return Span{}, errors.New("unsupported observation outcome")
		}
	}
	for k, claim := range o.Claims {
		match := false
		for _, attribute := range attributes {
			if attribute.Key == k && attribute.Value.String == claim {
				match = true
				break
			}
		}
		if !match {
			return Span{}, errors.New("span attribution conflicts with platform binding")
		}
	}
	return Span{Name: o.Operation, Kind: kind, TraceID: b.TraceID, SpanID: b.SpanID, ParentSpanID: b.ParentSpanID, Start: o.Start, End: o.End, Attributes: attributes, Links: append([]Link(nil), b.Links...)}, nil
}
