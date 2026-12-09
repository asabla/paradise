package portal

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asabla/paradise/internal/identity"
)

func TestDeploymentReviewBoundToActorAndProject(t *testing.T) {
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, bytes.Repeat([]byte{42}, 32), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenPublish("alpha", "https://portal.example.test", file, http.NewServeMux())
	if err != nil {
		t.Fatal(err)
	}
	caller := identity.Principal{Issuer: "https://id.example.test", Subject: "alice"}
	r := reviewed{Project: "alpha", Caller: caller, Proof: "sha256:example", Expires: time.Now().Add(time.Minute).Unix()}
	ticket := p.sign(r)
	if _, ok := p.verify(ticket, caller); !ok {
		t.Fatal("valid review rejected")
	}
	denied := []struct {
		ticket string
		caller identity.Principal
	}{{ticket + "a", caller}, {ticket, identity.Principal{Issuer: caller.Issuer, Subject: "bob"}}}
	r.Expires = time.Now().Add(-time.Second).Unix()
	denied = append(denied, struct {
		ticket string
		caller identity.Principal
	}{p.sign(r), caller})
	for _, test := range denied {
		if _, ok := p.verify(test.ticket, test.caller); ok {
			t.Fatal("invalid review accepted")
		}
	}
	second, err := OpenPublish("beta", p.origin, file, http.NewServeMux())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := second.verify(ticket, caller); ok {
		t.Fatal("foreign project review accepted")
	}
}
