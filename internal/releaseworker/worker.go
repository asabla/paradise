// Package releaseworker stages and observes independent workers for immutable project releases.
package releaseworker

import (
	"context"
	"errors"
	"strings"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/google/uuid"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const releaseLabel = "agents.paradise.dev/release-uid"

type Identity struct {
	AgentUID         types.UID `json:"agentUID"`
	ReleaseUID       types.UID `json:"releaseUID"`
	WorkerUID        types.UID `json:"workerUID"`
	WorkerName       string    `json:"workerName"`
	Image            string    `json:"image"`
	ProvenanceDigest string    `json:"provenanceDigest"`
	ProtocolVersion  string    `json:"protocolVersion"`
	Port             int       `json:"port"`
}

type Target struct {
	Client             client.Client
	Namespace, Release string
	ReleaseUID         types.UID
}

func (t Target) load(ctx context.Context) (*agents.AgentRelease, error) {
	if t.Namespace == "" || t.Release == "" {
		return nil, errors.New("namespace and release name required")
	}
	id, err := uuid.Parse(string(t.ReleaseUID))
	if err != nil || id.String() != string(t.ReleaseUID) || id == uuid.Nil {
		return nil, errors.New("canonical release UID required")
	}
	var r agents.AgentRelease
	if err := t.Client.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: t.Release}, &r); err != nil {
		return nil, err
	}
	if r.UID != t.ReleaseUID || !r.DeletionTimestamp.IsZero() {
		return nil, errors.New("release identity changed or is terminating")
	}
	var a agents.Agent
	if err := t.Client.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: r.Spec.Agent}, &a); err != nil {
		return nil, err
	}
	if a.UID != r.Spec.AgentUID || !a.DeletionTimestamp.IsZero() || a.Labels[releaseLabel] != "" {
		return nil, errors.New("source Agent identity changed or unavailable")
	}
	return &r, nil
}

func workerName(uid types.UID) string { return "rel-" + strings.ReplaceAll(string(uid), "-", "") }

func identity(r *agents.AgentRelease, w *agents.Agent) Identity {
	return Identity{AgentUID: r.Spec.AgentUID, ReleaseUID: r.UID, WorkerUID: w.UID, WorkerName: w.Name, Image: r.Spec.Workload.Image, ProvenanceDigest: r.Spec.ProvenanceDigest, ProtocolVersion: r.Spec.ProtocolVersion, Port: r.Spec.Workload.Port}
}

// Stage creates a fresh worker. A name conflict never grants authority to adopt
// an existing Agent. Retrying an ambiguous write requires its observed UID.
func (t Target) Stage(ctx context.Context) (Identity, error) {
	r, err := t.load(ctx)
	if err != nil {
		return Identity{}, err
	}
	w := agents.Agent{ObjectMeta: metav1.ObjectMeta{Name: workerName(r.UID), Namespace: r.Namespace, Labels: map[string]string{releaseLabel: string(r.UID)}}, Spec: r.Spec.Workload}
	if err = t.Client.Create(ctx, &w); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return Identity{}, errors.New("worker name already exists; inspect the original worker UID")
		}
		return Identity{}, err
	}
	return identity(r, &w), nil
}

// Ready resolves only the persisted worker identity and current controller
// observation. Signature verification and runtime recovery are separate gates.
func (t Target) Ready(ctx context.Context, expected types.UID) (Identity, error) {
	r, err := t.load(ctx)
	if err != nil {
		return Identity{}, err
	}
	var w agents.Agent
	if err = t.Client.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: workerName(r.UID)}, &w); err != nil {
		return Identity{}, err
	}
	if expected == "" || w.UID != expected || !w.DeletionTimestamp.IsZero() || w.Labels[releaseLabel] != string(r.UID) || w.Spec != r.Spec.Workload {
		return Identity{}, errors.New("worker identity or specification changed")
	}
	c := meta.FindStatusCondition(w.Status.Conditions, "Ready")
	if w.Spec.Suspended || w.Status.ObservedGeneration != w.Generation || c == nil || c.ObservedGeneration != w.Generation || c.Status != metav1.ConditionTrue {
		return Identity{}, errors.New("release worker is not ready at its current generation")
	}
	return identity(r, &w), nil
}

// Remove deletes only the exact, separately staged worker. Callers must commit
// its retirement in the routing store first. A retry after deletion is safe.
func (t Target) Remove(ctx context.Context, uid types.UID) error {
	if uid == "" {
		return errors.New("retirement requires an exact worker UID")
	}
	var w agents.Agent
	if err := t.Client.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: workerName(t.ReleaseUID)}, &w); err != nil {
		return client.IgnoreNotFound(err)
	}
	if w.UID != uid || w.Labels[releaseLabel] != string(t.ReleaseUID) {
		return errors.New("retired worker was replaced")
	}
	return client.IgnoreNotFound(t.Client.Delete(ctx, &w, client.Preconditions{UID: &w.UID, ResourceVersion: &w.ResourceVersion}))
}
