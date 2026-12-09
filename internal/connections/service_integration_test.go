//go:build integration

package connections

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/projectdb"
	"github.com/google/uuid"
)

func TestProjectConnection(t *testing.T) {
	dir := os.Getenv("PARADISE_CONNECTION_TEST_DIR")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	issuer := read("issuer")
	v, err := identity.Discover(t.Context(), issuer, "paradise-api")
	if err != nil {
		t.Fatal(err)
	}
	policyFile := filepath.Join(dir, "policy")
	pol, err := project.OpenPolicy(policyFile, issuer)
	if err != nil {
		t.Fatal(err)
	}
	remote, credential, calls := fixture(t)
	s := Service{Project: "alpha", Database: filepath.Join(dir, "writer"), Registry: fixtureRegistry(t, remote, credential, true), Policy: pol}
	api := httptest.NewTLSServer(v.Authenticated(s.Handler()))
	defer api.Close()
	query := func(want int, method, project, user, action string, payload any) []byte {
		t.Helper()
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, api.URL+"/v1/projects/"+project+"/connections"+action, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if user != "" {
			req.Header.Set("Authorization", "Bearer "+read(user+".token"))
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := api.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err = io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s returned %d, expected %d", method, action, res.StatusCode, want)
		}
		return b
	}
	query(401, "GET", "alpha", "", "", nil)
	query(403, "GET", "beta", "owner", "", nil)
	query(403, "GET", "alpha", "viewer", "", nil)
	list := query(200, "GET", "alpha", "owner", "", nil)
	if bytes.Contains(list, []byte(credential)) || bytes.Contains(list, []byte(remote.URL)) {
		t.Fatal("private connection information exposed")
	}
	var catalog struct {
		Connections []description `json:"connections"`
	}
	if err = json.Unmarshal(list, &catalog); err != nil || len(catalog.Connections) != 1 || !catalog.Connections[0].Approval {
		t.Fatal("invalid public catalog")
	}
	rev := catalog.Connections[0].Revision
	const action = "/office/business-hours"
	input := map[string]any{"revision": rev, "weekday": "mon"}
	query(404, "POST", "alpha", "owner", "/unknown/business-hours", input)
	query(403, "POST", "alpha", "owner", action, input)
	db, err := projectdb.Connect(t.Context(), filepath.Join(dir, "admin"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(t.Context())
	ticket := uuid.New()
	if _, err = db.Exec(t.Context(), "INSERT INTO paradise_connections.approvals(ticket,issuer,subject,revision,weekday,expires) VALUES($1,$2,$3,$4,'mon',now()+interval '3 minutes')", ticket, issuer, read("owner.id"), rev); err != nil {
		t.Fatal(err)
	}
	input["approval"] = ticket.String()
	query(403, "POST", "alpha", "other", action, input)
	input["weekday"] = "sun"
	query(403, "POST", "alpha", "owner", action, input)
	input["weekday"] = "mon"
	res := query(200, "POST", "alpha", "owner", action, input)
	var result struct{ Hours, RequestID string }
	if err = json.Unmarshal(res, &result); err != nil || result.Hours != "09:00-17:00" {
		t.Fatal("wrong MCP result")
	}
	query(403, "POST", "alpha", "owner", action, input)
	if calls.Load() != 1 {
		t.Fatal("approval replay executed remote call")
	}
	var outcome, subject string
	if err = db.QueryRow(t.Context(), "SELECT outcome,subject FROM paradise_connections.calls WHERE id=$1 AND reviewer=session_user", result.RequestID).Scan(&outcome, &subject); err != nil || outcome != "succeeded" || subject != read("owner.id") {
		t.Fatal("missing attributed audit entry")
	}
	// Changing the registered policy invalidates the client's prior review.
	simple := fixtureRegistry(t, remote, credential, false)
	cfg, err := os.ReadFile(simple)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.Registry, cfg, 0600); err != nil {
		t.Fatal(err)
	}
	delete(input, "approval")
	query(409, "POST", "alpha", "owner", action, input)
	list = query(200, "GET", "alpha", "owner", "", nil)
	if err = json.Unmarshal(list, &catalog); err != nil {
		t.Fatal(err)
	}
	input["revision"] = catalog.Connections[0].Revision
	query(200, "POST", "alpha", "owner", action, input)
	remote.Close()
	query(503, "POST", "alpha", "owner", action, input)
	if calls.Load() != 2 {
		t.Fatal("unexpected outbound retry")
	}
	if err = os.WriteFile(policyFile, []byte(`{"projects":{"alpha":{"namespace":"alpha","assignments":[]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	query(403, "POST", "alpha", "owner", action, input)
	writer, err := projectdb.Connect(t.Context(), s.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close(t.Context())
	if _, err = writer.Exec(t.Context(), "DELETE FROM paradise_connections.calls"); err == nil {
		t.Fatal("writer removed audit history")
	}
	if _, err = writer.Exec(t.Context(), "DELETE FROM paradise_connections.approvals"); err == nil {
		t.Fatal("writer altered approvals")
	}
}
