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
	Retirements{}.Register(mux)
	Workspaces{}.Register(mux)
	Deployments{}.Register(mux)
	Rollbacks{}.Register(mux)
	(Rollbacks{Promotion: true}).Register(mux)
	for _, p := range doc.Paths.Path {
		if !strings.HasPrefix(p.Name, "/v1/projects/") {
			continue
		}
		path := strings.NewReplacer("{project}", "alpha", "{agent}", "forecast", "{session}", "fc498f1d-619a-4b6a-9b97-a472106e0f3f").Replace(p.Name)
		methods := map[string]bool{http.MethodGet: p.Value.GetGet() != nil, http.MethodPost: p.Value.GetPost() != nil, http.MethodPut: p.Value.GetPut() != nil}
		for method, documented := range methods {
			_, pattern := mux.Handler(httptest.NewRequest(method, path, nil))
			if matched := pattern == method+" "+p.Name; matched != documented {
				t.Errorf("%s %s documented=%t matched %q", method, p.Name, documented, pattern)
			}
		}
	}
}
