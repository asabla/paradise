package releaseworker

import (
	"context"
	"errors"
	"sort"

	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Instance struct {
	PodUID      types.UID `json:"podUID"`
	PodName     string    `json:"podName"`
	ContainerID string    `json:"containerID"`
}

// Instances checks the live ownership chain before returning a runtime process.
// A restarted container inside the same Pod has a different container ID.
func (t Target) Instances(ctx context.Context, w Identity) ([]Instance, error) {
	var d apps.Deployment
	if err := t.Client.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: w.WorkerName}, &d); err != nil {
		return nil, err
	}
	o := metav1.GetControllerOf(&d)
	if !d.DeletionTimestamp.IsZero() || o == nil || o.Kind != "Agent" || o.APIVersion != "agents.paradise.dev/v1alpha1" || o.Name != w.WorkerName || o.UID != w.WorkerUID {
		return nil, errors.New("release deployment ownership changed")
	}
	opts := []client.ListOption{client.InNamespace(t.Namespace), client.MatchingLabels{"agents.paradise.dev/uid": string(w.WorkerUID)}}
	var sets apps.ReplicaSetList
	if err := t.Client.List(ctx, &sets, opts...); err != nil {
		return nil, err
	}
	owned := map[types.UID]string{}
	for _, rs := range sets.Items {
		if rs.DeletionTimestamp.IsZero() && metav1.IsControlledBy(&rs, &d) {
			owned[rs.UID] = rs.Name
		}
	}
	var pods core.PodList
	if err := t.Client.List(ctx, &pods, opts...); err != nil {
		return nil, err
	}
	var result []Instance
	for _, p := range pods.Items {
		parent := metav1.GetControllerOf(&p)
		if !p.DeletionTimestamp.IsZero() || p.Status.Phase != core.PodRunning || parent == nil || parent.Kind != "ReplicaSet" || parent.APIVersion != "apps/v1" || owned[parent.UID] != parent.Name {
			continue
		}
		ready := false
		for _, c := range p.Status.Conditions {
			if c.Type == core.PodReady && c.Status == core.ConditionTrue {
				ready = true
			}
		}
		if !ready || len(p.Spec.Containers) != 1 || p.Spec.Containers[0].Name != "runtime" || p.Spec.Containers[0].Image != w.Image {
			continue
		}
		for _, c := range p.Status.ContainerStatuses {
			if c.Name == "runtime" && c.Ready && c.State.Running != nil && c.ContainerID != "" {
				result = append(result, Instance{p.UID, p.Name, c.ContainerID})
			}
		}
	}
	if len(result) == 0 {
		return nil, errors.New("release has no ready owned runtime instance")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].PodUID < result[j].PodUID })
	return result, nil
}
