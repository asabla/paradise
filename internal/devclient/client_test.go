package devclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRedirectKeepsCredentialAtSelectedEndpoint(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	to := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect target received request") }))
	defer to.Close()
	from := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Error("missing scoped credential")
		}
		http.Redirect(w, r, to.URL, http.StatusSeeOther)
	}))
	defer from.Close()
	_, err := Call(context.Background(), Endpoint{URL: from.URL, TokenFile: token}, "GET", "/v1/identity", nil, nil)
	var remote *Error
	if !errors.As(err, &remote) || remote.Status != 303 {
		t.Fatalf("did not reject redirect: %v", err)
	}
}

func TestDeploymentPreconditions(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	const route = "/v1/projects/alpha/agents/sample/deployment"
	const manifest = `{"metadata":{"name":"sample"}}`
	for _, tc := range []struct {
		name, uid, version, query, match, none string
		dry                                    bool
	}{
		{name: "preview create", dry: true, query: "dryRun=true", none: "*"},
		{name: "create", none: "*"},
		{name: "preview update", dry: true, query: "dryRun=true", uid: "uid", version: "1234", match: `"1234"`},
		{name: "update", uid: "uid", version: "1234", match: `"1234"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut || r.URL.Path != route || r.URL.RawQuery != tc.query {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				if r.Header.Get("If-Match") != tc.match || r.Header.Get("If-None-Match") != tc.none || r.Header.Get("X-Agent-UID") != tc.uid {
					t.Error("incorrect write preconditions")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != manifest || r.Header.Get("Content-Type") != "application/json" {
					t.Error("manifest changed")
				}
			}))
			defer server.Close()
			res, err := Deploy(context.Background(), Endpoint{URL: server.URL, TokenFile: token}, route, []byte(manifest), tc.dry, tc.uid, tc.version)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
		})
	}
}
