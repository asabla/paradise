package evaljob

import (
	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/admission"
	"strings"
	"testing"
	"time"
)

func TestIsolatedPod(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	image := "registry.invalid/candidate@" + digest
	cfg := Config{Namespace: "eval", Observer: "registry.invalid/observer@" + digest, Proof: digest, Parallelism: 2, Deadline: time.Minute, CaseTimeout: 10 * time.Second}
	if _, err := cfg.Job(evaluation.Receipt{Cases: 2, Candidate: image, BundleDigest: "sha256:a"}, admission.Evidence{Image: image, ProvenanceDigest: digest}); err == nil {
		t.Fatal("accepted a truncated digest")
	}
	j, err := cfg.Job(evaluation.Receipt{Cases: 2, Candidate: image, BundleDigest: digest}, admission.Evidence{Image: image, ProvenanceDigest: digest})
	if err != nil {
		t.Fatal(err)
	}
	pod := j.Spec.Template.Spec
	if *pod.AutomountServiceAccountToken || *j.Spec.Completions != 2 || *j.Spec.Parallelism != 2 || pod.InitContainers[1].Image != image {
		t.Fatal("unisolated or unexpected evaluation Pod")
	}
	for _, m := range pod.InitContainers[1].VolumeMounts {
		if m.Name != "policy" && m.Name != "scratch" {
			t.Fatalf("candidate received mount %s", m.Name)
		}
	}
}
