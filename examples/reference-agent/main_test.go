package main

import (
	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRuntimeDiscovery(t *testing.T) {
	mux := handler()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, runtimev1.DiscoveryPath, nil))
	if w.Code != 200 {
		t.Fatalf("discovery status %d", w.Code)
	}
	d, err := runtimev1.Decode(w.Body)
	if err != nil || len(d.Profiles) != 0 {
		t.Fatalf("health fixture advertised execution: %+v, %v", d, err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("readiness status %d", w.Code)
	}
}
