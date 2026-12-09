package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/yaml"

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
			if name == "claude-agent-sdk" || name == "eve" {
				data, err := os.ReadFile(filepath.Join(dest, "deployment.yaml"))
				if err != nil {
					t.Fatal(err)
				}
				var deployment appsv1.Deployment
				if err := yaml.UnmarshalStrict(data, &deployment); err != nil {
					t.Fatal(err)
				}
				containers := deployment.Spec.Template.Spec.Containers
				valid := len(containers) == 1 && containers[0].Image == args[6]
				if name == "claude-agent-sdk" {
					valid = len(containers) == 2 && containers[0].Image == "" && containers[1].Image == args[6]
				}
				if deployment.Name != "forecast" || !valid {
					t.Fatalf("invalid worker deployment: %+v", containers)
				}
			} else {
				f, err := os.Open(filepath.Join(dest, "agent.json"))
				if err != nil {
					t.Fatal(err)
				}
				m, err := contract.Parse(f)
				f.Close()
				if err != nil || m.Metadata.Name != "forecast" || m.Spec.Framework != profile {
					t.Fatalf("invalid starter manifest: %+v %v", m, err)
				}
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
