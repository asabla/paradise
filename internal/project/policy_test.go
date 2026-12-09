package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		valid      bool
	}{
		{"empty policy", `{"projects":{}}`, true},
		{"empty project", `{"projects":{"team":{"namespace":"team-a","assignments":[]}}}`, true},
		{"unrecognized document", `{}`, false},
		{"unknown field", `{"projects":{},"everyone":"operator"}`, false},
		{"repeated key", `{"projects":{},"projects":{}}`, false},
		{"shared namespace", `{"projects":{"alpha":{"namespace":"x"},"beta":{"namespace":"x"}}}`, false},
		{"missing namespace", `{"projects":{"alpha":{}}}`, false},
		{"unknown role", `{"projects":{"alpha":{"namespace":"x","assignments":[{"issuer":"issuer","subject":"a","role":"admin"}]}}}`, false},
		{"foreign issuer", `{"projects":{"alpha":{"namespace":"x","assignments":[{"issuer":"other","subject":"a","role":"operator"}]}}}`, false},
		{"duplicate membership", `{"projects":{"a":{"namespace":"x","assignments":[{"issuer":"issuer","subject":"a","role":"viewer"},{"issuer":"issuer","subject":"a","role":"operator"}]}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "policy")
			if err := os.WriteFile(file, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := OpenPolicy(file, "issuer")
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t, error=%v", tc.valid, err)
			}
		})
	}
}
