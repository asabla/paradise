package sandbox

import (
	"bytes"
	"io"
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
