//go:build integration

package project_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
)

func TestVerifiedProjectAccess(t *testing.T) {
	dir := os.Getenv("PARADISE_PROJECT_TEST_DIR")
	if dir == "" {
		t.Fatal("run ./scripts/test-project-access")
	}
	issuer := os.Getenv("PARADISE_PROJECT_TEST_ISSUER")
	verifier, err := identity.Discover(t.Context(), issuer, "paradise-api")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "policy.json")
	policy, err := project.OpenPolicy(path, issuer)
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, user := range []string{"alice", "bob", "worker"} {
		b, err := os.ReadFile(filepath.Join(dir, user+".token"))
		if err != nil {
			t.Fatal(err)
		}
		tokens[user] = string(b)
	}

	// The maintainer's expected outcomes are independent of the production grant logic.
	operations := []project.Operation{project.ReadDefinition, project.ReadStatus, project.Submit, project.Update, project.Run, project.Stop, project.Delete, project.Rollback, "secrets.read", "membership.change", "", project.ReviewRelease}
	cases := []struct{ user, project, want string }{
		{"alice", "alpha", "110000000000"}, {"alice", "beta", "111111110001"},
		{"bob", "alpha", "111110000000"}, {"bob", "beta", "000000000000"},
		{"worker", "alpha", "111111110001"}, {"worker", "beta", "000000000000"},
		{"alice", "unknown", "000000000000"},
	}
	for _, tc := range cases {
		t.Run(tc.user+"-"+tc.project, func(t *testing.T) {
			for i, op := range operations {
				req := httptest.NewRequest("GET", "/", nil)
				req.Header.Set("Authorization", "Bearer "+tokens[tc.user])
				res := httptest.NewRecorder()
				verifier.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					ns, err := policy.Authorize(r.Context(), tc.project, op)
					if (err == nil) != (tc.want[i] == '1') || (err != nil && ns != "") {
						t.Errorf("%s unexpected grant or denial", op)
					}
				})).ServeHTTP(res, req)
				if res.Code != 200 {
					t.Fatalf("fixture identity failed: %d", res.Code)
				}
			}
		})
	}
	if _, err := policy.Authorize(context.Background(), "alpha", project.ReadDefinition); err == nil {
		t.Fatal("accepted unauthenticated service call")
	}
	if got, err := policy.AccessibleProjects(context.Background()); err == nil || len(got) != 0 {
		t.Fatal("listed projects for unauthenticated caller")
	}
	listProjects := func(user string, want []string, valid bool) {
		t.Helper()
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", "Bearer "+tokens[user])
		res := httptest.NewRecorder()
		verifier.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, err := policy.AccessibleProjects(r.Context())
			if (err == nil) != valid || !slices.Equal(got, want) {
				t.Errorf("project listing for %s: got %v, want %v, error %v", user, got, want, err)
			}
		})).ServeHTTP(res, req)
		if res.Code != 200 {
			t.Fatalf("fixture identity failed: %d", res.Code)
		}
	}
	listProjects("alice", []string{"alpha", "beta"}, true)
	listProjects("bob", []string{"alpha"}, true)
	listProjects("worker", []string{"alpha"}, true)

	request := func(user, route string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), "GET", "http://127.0.0.1:13222/v1/projects/"+route, nil)
		if err != nil {
			t.Fatal(err)
		}
		if token := tokens[user]; token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("X-Project", "alpha")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d want %d", user, route, res.StatusCode, want)
		}
		var data map[string]any
		if want == 200 {
			if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	for _, tc := range []struct {
		name     string
		replicas float64
	}{{"alpha", 1}, {"beta", 2}} {
		definition := request("alice", tc.name+"/agents/shared", 200)
		if definition["spec"].(map[string]any)["replicas"] != tc.replicas {
			t.Fatal("read another project's same-name agent")
		}
		status := request("alice", tc.name+"/agents/shared/status", 200)
		if status["generation"] != float64(1) || status["status"].(map[string]any)["observedGeneration"] != float64(1) {
			t.Fatal("wrong observed rollout")
		}
	}
	first := request("alice", "alpha/agents?limit=1", 200)
	cursor, ok := first["next"].(string)
	if !ok || cursor == "" {
		t.Fatal("missing continuation")
	}
	names := map[string]bool{}
	for _, page := range []map[string]any{first, request("alice", "alpha/agents?limit=1&cursor="+url.QueryEscape(cursor), 200)} {
		rows := page["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("page size %d", len(rows))
		}
		item := rows[0].(map[string]any)
		name := item["name"].(string)
		names[name] = true
		if name == "stale" && (item["ready"] != nil || item["generation"] != float64(2) || item["observedGeneration"] != float64(1)) {
			t.Fatal("stale generation presented as current")
		}
	}
	if !names["shared"] || !names["stale"] {
		t.Fatal("incorrect paginated catalog")
	}
	betaRows := request("alice", "beta/agents", 200)["items"].([]any)
	if len(betaRows) != 1 || betaRows[0].(map[string]any)["name"] != "shared" {
		t.Fatal("cross-project catalog data")
	}
	request("alice", "beta/agents?cursor="+url.QueryEscape(cursor), 400)
	request("worker", "beta/agents?limit=invalid", 403)
	request("alice", "alpha/agents?limit=101", 400)
	request("worker", "alpha/agents/shared", 200)
	request("worker", "beta/agents/shared", 403)
	request("bob", "beta/agents/absent", 403)
	request("bob", "alpha/agents/absent", 404)
	request("", "alpha/agents/shared", 401)
	tokens["invalid"] = "invalid"
	request("invalid", "alpha/agents/shared", 401)
	replace := func(contents string) {
		t.Helper()
		tmp := path + ".new"
		if err := os.WriteFile(tmp, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { replace(string(original)) })
	replace(`{"projects":{}}`)
	listProjects("alice", nil, true)
	request("alice", "alpha/agents/shared", 403)
	replace("{")
	listProjects("alice", nil, false)
	request("alice", "alpha/agents/shared", 503)
}
