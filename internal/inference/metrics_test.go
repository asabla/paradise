package inference

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBackendUsage(t *testing.T) {
	for _, tc := range []struct {
		name, usage string
		want        int
	}{
		{"measured", `{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}`, 200},
		{"unreported", `null`, 200},
		{"over reservation", `{"completion_tokens":9}`, 502},
		{"inconsistent total", `{"prompt_tokens":3,"completion_tokens":4,"total_tokens":8}`, 502},
		{"negative", `{"prompt_tokens":-3}`, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"model":"test","choices":[{"message":{"role":"assistant","content":"private fixture"}}],"usage":%s}`, tc.usage)
			}))
			defer model.Close()
			g := Gateway{Model: "test", client: model.Client(), backend: model.URL, metrics: newMetrics("reader")}
			_, usage, status := g.infer(t.Context(), request{Model: "test", MaxTokens: 8})
			if status != tc.want {
				t.Fatalf("status %d", status)
			}
			if status != http.StatusOK {
				return
			}
			g.metrics.observe(time.Now(), "succeeded", usage)
			rec := httptest.NewRecorder()
			g.metrics.handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			metrics := rec.Body.String()
			if strings.Contains(metrics, "private fixture") {
				t.Fatal("content exposed")
			}
			if tc.name == "measured" && (!strings.Contains(metrics, `paradise_model_tokens_total{kind="input"} 3`) || !strings.Contains(metrics, `paradise_model_tokens_total{kind="output"} 4`)) {
				t.Fatal("incorrect token metrics")
			}
			if tc.name == "unreported" && (!strings.Contains(metrics, "paradise_model_usage_unavailable_total 1") || strings.Contains(metrics, "paradise_model_tokens_total")) {
				t.Fatal("missing usage reported incorrectly")
			}
		})
	}
}
