package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
)

func TestRunningAdapter(t *testing.T) {
	const service = `{"name":"service","persistence":"none"}`
	const job = `{"name":"job","persistence":"process","cancellation":true}`
	doc := func(profiles string) string {
		return `{"protocolVersion":"paradise.runtime/v1","profiles":[` + profiles + `]}`
	}
	want := doc(service + "," + job)
	for _, tc := range []struct {
		name, body, media, failure string
		ready                      int
	}{
		{"reordered", doc(job + "," + service), "application/json; charset=utf-8", "", 204},
		{"missing service", doc(job), "application/json", "differ from expected", 204},
		{"extra capability", strings.Replace(want, `"none"`, `"none","approvals":true`, 1), "application/json", "differ from expected", 204},
		{"not ready", want, "application/json", "/readyz returned HTTP 503", 503},
		{"redirected", want, "application/json", "/readyz returned HTTP 302", 302},
		{"incorrect media", want, "text/plain", "requires application/json", 204},
		{"malformed", "{", "application/json", runtimev1.DiscoveryPath, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
			mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
				if tc.ready == 302 {
					w.Header().Set("Location", "/healthz")
				}
				w.WriteHeader(tc.ready)
			})
			mux.HandleFunc("GET "+runtimev1.DiscoveryPath, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.media)
				_, _ = w.Write([]byte(tc.body))
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			err := check(t.Context(), server.URL, strings.NewReader(want))
			if tc.failure == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.failure) {
				t.Fatalf("want %q, got %v", tc.failure, err)
			}
		})
	}
}
