//go:build integration

package main

import (
	"context"
	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"os"
	"path/filepath"
	"testing"

	"encoding/json"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/releaseworker"
	"github.com/asabla/paradise/internal/runproof"
	"k8s.io/client-go/tools/clientcmd"
)

func TestOriginInKubernetes(t *testing.T) {
	dir := os.Getenv("PARADISE_PROJECT_TEST_DIR")
	if dir == "" {
		t.Fatal("runtime fixture is required")
	}
	var receipt runproof.Receipt
	b, err := os.ReadFile(filepath.Join(dir, "origin-receipt"))
	if err != nil || json.Unmarshal(b, &receipt) != nil || !receipt.Valid() {
		t.Fatal("missing private receipt")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := identity.Discover(t.Context(), "http://127.0.0.1:8080/realms/paradise-local", "paradise-runtime")
	if err != nil {
		t.Fatal(err)
	}
	caller := func(user string) context.Context {
		b, err := os.ReadFile(filepath.Join(dir, user+".token"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, err := v.BearerContext(t.Context(), string(b))
		if err != nil {
			t.Fatal(err)
		}
		return ctx
	}
	check := func(user, project string, r runproof.Receipt, hash string) error {
		return verifyOrigin(caller(user), cfg, os.Getenv("PARADISE_RUNTIME_TEST_NAMESPACE"), project, 8081, releaseworker.Instance{PodName: "runtime"}, r, hash)
	}
	if err := check("bob", "alpha", receipt, ""); err != nil {
		t.Fatal(err)
	}
	if check("alice", "alpha", receipt, "") == nil || check("bob", "beta", receipt, "") == nil {
		t.Fatal("foreign origin accepted")
	}
	var obs telemetry.Observation
	bytes, err := os.ReadFile(filepath.Join(dir, "observed-interval"))
	if err != nil || json.Unmarshal(bytes, &obs) != nil {
		t.Fatal("missing observed interval")
	}
	if err := check("bob", "alpha", receipt, obs.Digest()); err != nil {
		t.Fatal(err)
	}
	obs.End = "1"
	if check("bob", "alpha", receipt, obs.Digest()) == nil {
		t.Fatal("altered interval accepted")
	}
	receipt.Key = runproof.Random()
	if check("bob", "alpha", receipt, "") == nil {
		t.Fatal("incorrect receipt key accepted")
	}
}
