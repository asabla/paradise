package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/asabla/paradise/internal/identity"
)

func TestSessionSurvivesCancellationAndEviction(t *testing.T) {
	execute := func(ctx context.Context, input, previous json.RawMessage, c *Control) (json.RawMessage, error) {
		if string(input) == `"pause"` {
			_, err := c.AwaitApproval(ctx)
			return nil, err
		}
		if string(input) == `"resume"` {
			return previous, nil
		}
		return input, nil
	}
	engine, err := New(1, 4, execute)
	if err != nil {
		t.Fatal(err)
	}
	owner := scope{"alpha", identity.Principal{Issuer: "fixture", Subject: "caller"}}
	submit := func(owner scope, session, input string) Status {
		t.Helper()
		s, err := engine.submit(t.Context(), owner, Invocation{Profile: "session", Session: session, Input: json.RawMessage(input)})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	wait := func(id, want string) Status {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			_, changed, _, err := engine.replay(owner, id, 0)
			if err != nil {
				t.Fatal(err)
			}
			s, err := engine.status(owner, id)
			if err != nil {
				t.Fatal(err)
			}
			if s.State == want {
				return s
			}
			select {
			case <-changed:
			case <-deadline:
				t.Fatalf("expected %s, got %s", want, s.State)
			}
		}
	}
	first := submit(owner, "", `"original"`)
	wait(first.ID, "completed")
	paused := submit(owner, first.Session, `"pause"`)
	wait(paused.ID, "paused")
	if _, err := engine.status(owner, first.ID); !errors.Is(err, errMissing) {
		t.Fatalf("expected eviction, got %v", err)
	}
	if _, err := engine.submit(t.Context(), owner, Invocation{Profile: "job"}); !errors.Is(err, errFull) {
		t.Fatalf("active run evicted: %v", err)
	}
	secondOwner := scope{"beta", owner.principal}
	submit(secondOwner, "", `"separate project"`)
	if err := engine.cancelRun(owner, paused.ID); err != nil {
		t.Fatal(err)
	}
	resumed := submit(owner, paused.Session, `"resume"`)
	if got := wait(resumed.ID, "completed"); string(got.Result) != `"original"` {
		t.Fatal("cancelled session lost successful result")
	}
}
