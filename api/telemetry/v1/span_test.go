package telemetry

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestBindSpan(t *testing.T) {
	b := Binding{Project: "alpha", AgentUID: "758437fb-ae29-467c-8e44-687acd81d228", ReleaseUID: "329b994b-dd05-430d-b816-71a23e28f65e", RunID: "a03368d1-1b54-4b79-9aec-d15598c8f143", Source: "runtime", TraceID: strings.Repeat("a", 32), SpanID: strings.Repeat("b", 16)}
	message := `{"operation":"invoke_agent","startTimeUnixNano":"10","endTimeUnixNano":"20"}`
	span, err := BindSpan(b, []byte(message))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(span)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(b.RunID)) || bytes.Contains(encoded, []byte("completed")) {
		t.Fatal("unexpected run attribution")
	}
	for _, extra := range []string{
		`"claims":{"paradise.project.name":"beta"}`, `"claims":{"paradise.agent.uid":"foreign"}`,
		`"claims":{"paradise.run.state":"completed"}`, `"prompt":"private fixture input"`,
		`"claims":{"gen_ai.response":"private response"}`, `"operation":"invoke_agent"`,
	} {
		if _, err := BindSpan(b, []byte(strings.TrimSuffix(message, "}")+","+extra+"}")); err == nil {
			t.Fatalf("accepted %s", extra)
		}
	}
	b.Source = "sandbox"
	b.Links = []Link{{strings.Repeat("c", 32), strings.Repeat("d", 16)}}
	span, err = BindSpan(b, []byte(strings.Replace(message, "invoke_agent", "execute_tool", 1)))
	if err != nil || len(span.Links) != 1 || span.Links[0] != b.Links[0] {
		t.Fatal(span, err)
	}
	b.TraceID = strings.Repeat("0", 32)
	if _, err := BindSpan(b, []byte(message)); err == nil {
		t.Fatal("accepted all-zero trace ID")
	}
}

func TestMeasuredUsageBelongsToSuccessfulInference(t *testing.T) {
	b := Binding{Project: "alpha", AgentUID: "0d674727-a71a-4b3c-85c1-02075ef1c176", ReleaseUID: "0d674727-a71a-4b3c-85c1-02075ef1c177", RunID: "0d674727-a71a-4b3c-85c1-02075ef1c178", Source: "inference", TraceID: "11111111111111111111111111111111", SpanID: "2222222222222222"}
	body := []byte(`{"operation":"chat","outcome":"succeeded","startTimeUnixNano":"1","endTimeUnixNano":"2","usage":{"input":8,"output":0}}`)
	span, err := BindSpan(b, body)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]string{}
	for _, attr := range span.Attributes {
		if attr.Value.Int != "" {
			counts[attr.Key] = attr.Value.Int
		}
	}
	if len(counts) != 2 || counts["gen_ai.usage.input_tokens"] != "8" || counts["gen_ai.usage.output_tokens"] != "0" {
		t.Fatal(counts)
	}
	b.Source = "sandbox"
	if _, err = BindSpan(b, []byte(`{"operation":"execute_tool","outcome":"succeeded","startTimeUnixNano":"1","endTimeUnixNano":"2","usage":{"output":0}}`)); err == nil {
		t.Fatal("sandbox reported model usage")
	}
}
