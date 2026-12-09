//go:build integration

package recovery_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cluster struct {
	kubeconfig string
	context    string
}

func (c cluster) kubectl(input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", append([]string{"--kubeconfig", c.kubeconfig, "--context", c.context, "-n", "paradise-local"}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	return cmd.CombinedOutput()
}

func (c cluster) must(t *testing.T, input []byte, args ...string) string {
	t.Helper()
	output, err := c.kubectl(input, args...)
	if err != nil {
		t.Fatalf("kubectl %v: %s (%v)", args, output, err)
	}
	return strings.TrimSpace(string(output))
}

func TestRecovery(t *testing.T) {
	// scripts/test-recovery creates this directory and its own checkout.
	dir := os.Getenv("PARADISE_RECOVERY_CHECKOUT")
	if dir == "" {
		t.Fatal("run ./scripts/test-recovery to create the disposable cluster")
	}
	state := filepath.Join(dir, ".paradise-local")
	id, err := os.ReadFile(filepath.Join(state, "id"))
	if err != nil {
		t.Fatal(err)
	}
	owner := strings.TrimSpace(string(id))
	if len(owner) != 36 {
		t.Fatal("missing disposable cluster identifier")
	}
	c := cluster{filepath.Join(state, "kubeconfig"), "k3d-paradise-" + owner[:8]}
	if result := c.must(t, nil, "get", "--raw=/readyz"); result != "ok" {
		t.Fatalf("API server not ready: %s", result)
	}
	t.Run("ConcurrentRetryAndRestore", c.retryAndRestore)
	t.Run("PodReplacement", c.replacePod)
	t.Run("ProviderOutage", c.providerOutage)
}

func (c cluster) retryAndRestore(t *testing.T) {
	// The fixture clock advances only when the scenario advances it. Wall-clock
	// deadlines are separate and bound communication with real components.
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const name = "recovery-checkpoint"
	makeRecord := func(at time.Time, value string) []byte {
		object := map[string]any{
			"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]string{"name": name},
			"data": map[string]string{"updatedAt": at.Format(time.RFC3339), "value": value},
		}
		raw, err := json.Marshal(object)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	record := makeRecord(clock, "original")
	apply := []string{"apply", "--server-side", "--field-manager=recovery-harness", "-f", "-"}
	c.must(t, record, apply...)
	uid := c.must(t, nil, "get", "cm", name, "-o", "jsonpath={.metadata.uid}")
	results := make(chan error, 4)
	for range cap(results) {
		go func() {
			output, err := c.kubectl(record, apply...)
			if err != nil {
				err = fmt.Errorf("%w: %s", err, output)
			}
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if got := c.must(t, nil, "get", "cm", name, "-o", "jsonpath={.metadata.uid}"); got != uid {
		t.Fatalf("retry replaced the checkpoint: %s != %s", got, uid)
	}
	data := func() string {
		return c.must(t, nil, "get", "cm", name, "-o", "jsonpath={.data.updatedAt}/{.data.value}")
	}
	snapshot := data()
	if snapshot != "2026-01-01T00:00:00Z/original" {
		t.Fatalf("unexpected checkpoint: %s", snapshot)
	}
	backup := c.must(t, nil, "get", "cm", name, "-o", "json")
	var saved struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal([]byte(backup), &saved); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Minute)
	c.must(t, makeRecord(clock, "changed"), apply...)
	if got := data(); got != "2026-01-01T00:01:00Z/changed" {
		t.Fatalf("mutation not observed: %s", got)
	}
	c.must(t, nil, "delete", "cm", name)
	restore := c.must(t, nil, "create", "cm", name, "--from-literal=value="+saved.Data["value"], "--from-literal=updatedAt="+saved.Data["updatedAt"], "--dry-run=client", "-o", "json")
	c.must(t, []byte(restore), "create", "-f", "-")
	if got := data(); got != snapshot {
		t.Fatalf("restore returned %s, expected %s", got, snapshot)
	}
}

func (c cluster) replacePod(t *testing.T) {
	const selector = "app.kubernetes.io/name=document-assistant"
	old := c.must(t, nil, "get", "pod", "-l", selector, "-o", "jsonpath={.items[0].metadata.name}")
	c.must(t, nil, "delete", "pod", old, "--timeout=2m")
	c.must(t, nil, "rollout", "status", "deploy/document-assistant", "--timeout=3m")
	next := c.must(t, nil, "get", "pod", "-l", selector, "-o", "jsonpath={.items[0].metadata.name}")
	if old == next || next == "" {
		t.Fatalf("expected replacement for %s, got %s", old, next)
	}
}

func (c cluster) providerOutage(t *testing.T) {
	c.must(t, nil, "expose", "deploy/identity", "--name=harness-provider", "--port=8080")
	const discovery = "/api/v1/namespaces/paradise-local/services/http:harness-provider:8080/proxy/realms/paradise-local/.well-known/openid-configuration"
	probe := func() string {
		raw := c.must(t, nil, "get", "--raw="+discovery)
		var doc struct {
			Issuer string `json:"issuer"`
		}
		if err := json.Unmarshal([]byte(raw), &doc); err != nil || !strings.HasSuffix(doc.Issuer, "/realms/paradise-local") {
			t.Fatalf("unexpected OIDC discovery document: %v", err)
		}
		return doc.Issuer
	}
	c.must(t, nil, "wait", "endpointslice", "-l", "kubernetes.io/service-name=harness-provider", "--for=create", "--timeout=1m")
	issuer := probe()
	c.must(t, nil, "scale", "deploy/identity", "--replicas=0")
	c.must(t, nil, "wait", "pod", "-l", "app=identity", "--for=delete", "--timeout=2m")
	out, err := c.kubectl(nil, "get", "--raw="+discovery)
	if err == nil || !bytes.Contains(out, []byte("ServiceUnavailable")) {
		t.Fatalf("expected observable provider outage, got %s (%v)", out, err)
	}
	c.must(t, nil, "scale", "deploy/identity", "--replicas=1")
	c.must(t, nil, "rollout", "status", "deploy/identity", "--timeout=3m")
	if got := probe(); got != issuer {
		t.Fatalf("issuer changed on restart: %s", got)
	}
}
