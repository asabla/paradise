package portal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkbenchMap(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"projects":{"alpha":["document-assistant"]}}`, true},
		{`{"projects":{"alpha":["../../foreign"]}}`, false},
		{`{"projects":{"alpha":["a","a"]}}`, false},
		{`{"projects":{"alpha":["one"],"alpha":["two"]}}`, false},
		{`{"projects":{"alpha":["a"]},"url":"https://foreign.invalid"}`, false},
	} {
		p := filepath.Join(t.TempDir(), "map.json")
		if e := os.WriteFile(p, []byte(tc.raw), 0600); e != nil {
			t.Fatal(e)
		}
		w, e := OpenWorkbenches(p)
		if (e == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.raw, e)
		}
		if tc.valid && (w.Path("alpha", "document-assistant") != "/workbench/runtime/alpha/document-assistant" || w.Path("beta", "document-assistant") != "" || w.Path("alpha", "other") != "") {
			t.Fatal("unexpected runtime mapping")
		}
	}
}
