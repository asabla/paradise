package audit

import (
	"crypto/tls"
	"testing"
)

func TestVerifiedIdentityRequired(t *testing.T) {
	s := &Store{}
	if err := s.Record(t.Context(), Target{}, "received"); err == nil {
		t.Fatal("accepted a lifecycle event without a verified caller")
	}
}

func TestAuditTransport(t *testing.T) {
	if secureHost("database.internal", nil) || secureHost("database.internal", &tls.Config{InsecureSkipVerify: true}) {
		t.Fatal("remote database allowed unverified transport")
	}
	if !secureHost("localhost", nil) || !secureHost("::1", nil) || !secureHost("/tmp/socket", nil) ||
		!secureHost("database.internal", &tls.Config{ServerName: "database.internal"}) {
		t.Fatal("refused local or verified transport")
	}
}
