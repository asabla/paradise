package sandbox

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

// io.Copy must also respect the limit when its source only implements Read.
func TestNativeOutputLimit(t *testing.T) {
	var out limited
	in := struct{ io.Reader }{bytes.NewReader(make([]byte, (1<<20)+1))}
	if _, err := io.Copy(&out, in); err == nil || out.data.Len() > 1<<20 {
		t.Fatalf("excessive CLI output accepted, buffered %d bytes", out.data.Len())
	}
}

func TestRoutableName(t *testing.T) {
	uid := "99e1a3e6-d2b6-46ce-86f5-26d6187a057c"
	a := name(uid)
	if len(a) > 19 || !strings.HasPrefix(a, "p-") || a != name(uid) || a == name("99e1a3e6-d2b6-46ce-86f5-26d6187a057d") {
		t.Fatalf("invalid routable name %q", a)
	}
}

func TestDeletingWorkspaceCannotBeResumed(t *testing.T) {
	phase, err := (Controller{}).apply(context.Background(), &remote{Phase: "Deleting"}, "Running")
	if phase != "Missing" || err != nil {
		t.Fatalf("deleting workspace returned %q, %v", phase, err)
	}
}
