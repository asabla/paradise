//go:build integration

package audit

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/asabla/paradise/internal/identity"
	"github.com/jackc/pgx/v5"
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
			if err := s.appendAction(t.Context(), actor, "agent.retire", call, result); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if err := s.appendAction(t.Context(), actor, "agent.retire", call, "request body"); err == nil {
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

func TestAuditWriterPrivilegesBeforeMaintenance(t *testing.T) {
	adminFile := os.Getenv("PARADISE_AUDIT_TEST_ADMIN_CONFIG")
	writerFile := os.Getenv("PARADISE_AUDIT_TEST_CONFIG")
	dsn, err := os.ReadFile(adminFile)
	if err != nil {
		t.Fatal(err)
	}
	db, err := pgx.Connect(t.Context(), strings.TrimSpace(string(dsn)))
	if err != nil {
		t.Fatal("cannot connect as fixture owner")
	}
	defer db.Close(context.Background())
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO paradise_audit.lifecycle_events
    (recorded_at,issuer,subject,project,operation,agent,target_uid,resource_version,request_id,result)
    VALUES(now()-interval '2 hours','fixture','fixture','preflight','agent.retire','fixture','','',
           '34a1308e-8937-433e-829a-fac71eff9e24','received')`)
	refuse := func(file string) {
		t.Helper()
		store, err := Open(t.Context(), file)
		if store != nil {
			store.Close()
		}
		if !errors.Is(err, errAuditPrivileges) {
			t.Fatalf("expected writer privilege rejection, got %v", err)
		}
		var count int
		if err := db.QueryRow(t.Context(), "SELECT count(*) FROM paradise_audit.lifecycle_events WHERE project='preflight'").Scan(&count); err != nil || count != 1 {
			t.Fatalf("rejected role altered archived event: count=%d, error=%v", count, err)
		}
	}
	refuse(adminFile)
	for _, grant := range []string{
		"SELECT(subject) ON paradise_audit.lifecycle_events",
		"INSERT(recorded_at) ON paradise_audit.lifecycle_events",
		"TRUNCATE ON paradise_audit.lifecycle_events",
		"UPDATE(seconds) ON paradise_audit.retention",
	} {
		exec("GRANT " + grant + " TO audit_writer")
		refuse(writerFile)
		exec("REVOKE " + grant + " FROM audit_writer")
	}
	exec("CREATE ROLE fixture_history_reader")
	exec("GRANT SELECT ON paradise_audit.lifecycle_events TO fixture_history_reader")
	exec("GRANT fixture_history_reader TO audit_writer WITH INHERIT FALSE, SET TRUE")
	refuse(writerFile)
	exec("REVOKE fixture_history_reader FROM audit_writer")
	exec("REVOKE SELECT ON paradise_audit.lifecycle_events FROM fixture_history_reader")
	exec("DROP ROLE fixture_history_reader")
	exec("REVOKE INSERT(result) ON paradise_audit.lifecycle_events FROM audit_writer")
	refuse(writerFile)
	exec("GRANT INSERT(result) ON paradise_audit.lifecycle_events TO audit_writer")
	s, err := Open(t.Context(), writerFile)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	var count int
	if err := db.QueryRow(t.Context(), "SELECT count(*) FROM paradise_audit.lifecycle_events WHERE project='preflight'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("restricted writer did not resume retention: count=%d, error=%v", count, err)
	}
}
