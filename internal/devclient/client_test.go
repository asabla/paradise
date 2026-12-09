package devclient

import (
	"context"
	"errors"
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
