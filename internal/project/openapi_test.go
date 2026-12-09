package project

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	openapiv3 "github.com/google/gnostic-models/openapiv3"
)

func TestDocumentedProjectRoutes(t *testing.T) {
	data, err := os.ReadFile("../../api/http/v1/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := openapiv3.ParseDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	mux := Agents{}.Handler().(*http.ServeMux)
	for _, p := range doc.Paths.Path {
		if !strings.HasPrefix(p.Name, "/v1/projects/") {
			continue
		}
		path := strings.NewReplacer("{project}", "alpha", "{agent}", "forecast").Replace(p.Name)
		_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, path, nil))
		if pattern != "GET "+p.Name || p.Value.GetGet() == nil {
			t.Errorf("documented route %s matched %q", p.Name, pattern)
		}
	}
}
