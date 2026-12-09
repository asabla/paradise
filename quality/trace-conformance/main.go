// Command trace-conformance emits synthetic, platform-bound runtime and sandbox
// spans for the disposable collector suite. It has no network or credentials.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/google/uuid"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("expected runtime trace ID, runtime span ID and sandbox span ID")
	}
	trace, runtime, sandbox := os.Args[1], os.Args[2], os.Args[3]
	b := telemetry.Binding{Project: "trace-fixture", AgentUID: uuid.NewString(), ReleaseUID: uuid.NewString(), RunID: uuid.NewString(), SessionID: uuid.NewString(), TraceID: trace, SpanID: runtime, Source: "runtime"}
	now := time.Now().UnixNano()
	observation := func(op string) []byte {
		return []byte(fmt.Sprintf(`{"operation":%q,"startTimeUnixNano":"%d","endTimeUnixNano":"%d"}`, op, now-1000000, now))
	}
	one, err := telemetry.BindSpan(b, observation("invoke_agent"))
	if err != nil {
		log.Fatal(err)
	}
	b.SpanID = sandbox
	b.Source = "sandbox"
	b.ParentSpanID = runtime
	two, err := telemetry.BindSpan(b, observation("execute_tool"))
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode([]telemetry.Span{one, two}); err != nil {
		log.Fatal(err)
	}
}
