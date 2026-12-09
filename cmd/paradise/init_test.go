package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/asabla/paradise/internal/contract"
)

func TestInitPreservesProjects(t *testing.T) {
	for name, profile := range starterProfiles {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "project")
			args := []string{"init", "--framework", name, "--name", "forecast", "--image", "registry.invalid/forecast@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", dest}
			if err := run(args, io.Discard); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(filepath.Join(dest, "agent.json"))
			if err != nil {
				t.Fatal(err)
			}
			m, err := contract.Parse(f)
			f.Close()
			if err != nil || m.Metadata.Name != "forecast" || m.Spec.Framework != profile {
				t.Fatalf("invalid starter manifest: %+v %v", m, err)
			}
			dockerfile := filepath.Join(dest, "Dockerfile")
			if err := os.WriteFile(dockerfile, []byte("# developer edit"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := run(args, io.Discard); err == nil {
				t.Fatal("reinitializing an existing directory succeeded")
			}
			content, err := os.ReadFile(dockerfile)
			if err != nil || string(content) != "# developer edit" {
				t.Fatal("existing project was altered")
			}
		})
	}
}
