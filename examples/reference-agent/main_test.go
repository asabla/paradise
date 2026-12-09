package main

import (
	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	response := httptest.NewRecorder()
	handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected health response: %d %s", response.Code, response.Body.String())
	}
}

func TestUnknownRoute(t *testing.T) {
	response := httptest.NewRecorder()
	handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", response.Code)
	}
}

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
