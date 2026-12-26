//go:build integration

package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/projectdb"
	"github.com/google/uuid"
)

func TestPostgresSessionContinuation(t *testing.T) {
	file := os.Getenv("PARADISE_SESSION_TEST_DSN")
	if file == "" {
		t.Skip("requires disposable project PostgreSQL writer")
	}
	release := uuid.NewString()
	started := make(chan struct{}, 1)
	execute := func(ctx context.Context, input, prev json.RawMessage, _ *Control) (json.RawMessage, error) {
		switch string(input) {
		case `"restore"`:
			return prev, nil
		case `"pause"`:
			started <- struct{}{}
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			return input, nil
		}
	}
	engine := func(project, release string) (*Engine, error) {
		e, err := New(6, 8, execute)
		if err != nil {
			t.Fatal(err)
		}
		return e, e.ConfigureSessions(t.Context(), file, project, release)
	}
	host, err := engine("alpha", release)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine("beta", release); err == nil {
		t.Fatal("cross-project writer accepted")
	}
	owner := scope{"alpha", identity.Principal{Issuer: "fixture", Subject: "alice"}}
	submit := func(h *Engine, caller scope, session, input string) (Status, error) {
		return h.submit(t.Context(), caller, Invocation{Profile: "session", Session: session, Input: json.RawMessage(input)})
	}
	wait := func(h *Engine, s Status) Status {
		deadline := time.After(5 * time.Second)
		for {
			_, changed, _, err := h.replay(owner, s.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			v, err := h.status(owner, s.ID)
			if err != nil {
				t.Fatal(err)
			}
			if v.State == "completed" {
				return v
			}
			if v.State == "failed" {
				t.Fatal("session failed")
			}
			select {
			case <-changed:
			case <-deadline:
				t.Fatal("session timed out")
			}
		}
	}
	initial, err := submit(host, owner, "", `"known-bytes"`)
	if err != nil {
		t.Fatal(err)
	}
	wait(host, initial)
	next, err := engine("alpha", release)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = next.status(owner, initial.ID); !errors.Is(err, errMissing) {
		t.Fatal("old run became live")
	}
	if _, err = submit(next, scope{"alpha", identity.Principal{Issuer: "fixture", Subject: "bob"}}, initial.Session, `"restore"`); !errors.Is(err, errMissing) {
		t.Fatal("foreign owner recovered session")
	}
	wrong, err := engine("alpha", uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = submit(wrong, owner, initial.Session, `"restore"`); !errors.Is(err, errMissing) {
		t.Fatal("foreign release recovered session")
	}
	hold, err := submit(next, owner, initial.Session, `"pause"`)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not start")
	}
	if _, err = submit(host, owner, initial.Session, `"other"`); !errors.Is(err, errBusy) {
		t.Fatal("concurrent second host accepted a session turn")
	}
	if err = next.cancelRun(owner, hold.ID); err != nil {
		t.Fatal(err)
	}
	var resumed Status
	for deadline := time.Now().Add(5 * time.Second); ; {
		resumed, err = submit(host, owner, initial.Session, `"restore"`)
		if err == nil {
			break
		}
		if !errors.Is(err, errBusy) || time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v := wait(host, resumed); string(v.Result) != `"known-bytes"` {
		t.Fatal("last completed session result lost")
	}
	reader := os.Getenv("PARADISE_SESSION_HISTORY_TEST_DSN")
	if reader == "" {
		return
	}
	afterRestart, err := submit(next, owner, initial.Session, `"restore"`)
	if err != nil {
		t.Fatal(err)
	}
	if v := wait(next, afterRestart); string(v.Result) != `"known-bytes"` {
		t.Fatal("replacement host did not load the last revision")
	}
	db, err := projectdb.Connect(t.Context(), reader)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(t.Context())
	wantRuns := []string{afterRestart.ID, resumed.ID, initial.ID}
	wantSources := []string{"recovered", "continued", "initial"}
	rows, err := db.Query(t.Context(), `SELECT release_uid,revision,run_uid,recovery
		FROM paradise_state.runtime_history($1,$2,NULL,NULL)`, projectdb.RuntimeHistoryOwnerKey(owner.principal), initial.Session)
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for rows.Next() {
		var gotRelease, run, source string
		var revision int
		if err = rows.Scan(&gotRelease, &revision, &run, &source); err != nil {
			t.Fatal(err)
		}
		if i >= len(wantRuns) || gotRelease != release || revision != len(wantRuns)-i || run != wantRuns[i] || source != wantSources[i] {
			t.Fatalf("unexpected checkpoint row %s %d %s %s", gotRelease, revision, run, source)
		}
		i++
	}
	if rows.Err() != nil || i != len(wantRuns) {
		t.Fatalf("checkpoint history contained %d rows: %v", i, rows.Err())
	}
	for _, foreign := range []identity.Principal{{Issuer: "fixture", Subject: "bob"}, {Issuer: "other", Subject: "alice"}} {
		var count int
		err = db.QueryRow(t.Context(), "SELECT count(*) FROM paradise_state.runtime_history($1,$2,NULL,NULL)",
			projectdb.RuntimeHistoryOwnerKey(foreign), initial.Session).Scan(&count)
		if err != nil || count != 0 {
			t.Fatalf("foreign history returned %d rows: %v", count, err)
		}
	}
	var cursorRevision int
	err = db.QueryRow(t.Context(), "SELECT revision FROM paradise_state.runtime_history($1,$2,$3,2)",
		projectdb.RuntimeHistoryOwnerKey(owner.principal), initial.Session, release).Scan(&cursorRevision)
	if err != nil || cursorRevision != 1 {
		t.Fatalf("checkpoint cursor returned revision %d: %v", cursorRevision, err)
	}
	if _, err = db.Exec(t.Context(), "SELECT payload FROM paradise_state.checkpoints"); err == nil {
		t.Fatal("history login read checkpoint payloads")
	}

}
