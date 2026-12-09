//go:build integration

package audit

import (
	"os"
	"sync"
	"testing"

	"github.com/asabla/paradise/internal/identity"
)

func TestDatabaseAudit(t *testing.T) {
	s, err := Open(t.Context(), os.Getenv("PARADISE_AUDIT_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := Target{"weather", "forecast", "fixture-uid", "203", "1531f97e-8ced-4da5-8af1-f45e95fcbde2"}
	actor := identity.Principal{Issuer: "https://issuer.example.invalid", Subject: "fixture-user"}
	var group sync.WaitGroup
	for _, result := range []string{"received", "denied", "invalid", "accepted", "complete", "conflict", "unavailable"} {
		group.Go(func() {
			if err := s.append(t.Context(), actor, call, result); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if err := s.append(t.Context(), actor, call, "request body"); err == nil {
		t.Fatal("stored an arbitrary result as audit data")
	}
	for _, query := range []string{
		"SELECT * FROM paradise_audit.lifecycle_events",
		"DELETE FROM paradise_audit.lifecycle_events",
		"UPDATE paradise_audit.retention SET seconds=1",
	} {
		if _, err := s.pool.Exec(t.Context(), query); err == nil {
			t.Fatalf("audit writer accepted unexpected permission: %s", query)
		}
	}
}
