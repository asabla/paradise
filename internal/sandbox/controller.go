package sandbox

import (
	"context"
	"strings"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Controller struct {
	Client             client.Client
	Reader             client.Reader
	Native             Native
	Project, Namespace string
}

func (c Controller) Reconcile(ctx context.Context, key ctrl.Request) (ctrl.Result, error) {
	again := ctrl.Result{RequeueAfter: 10 * time.Second}
	if key.Namespace != c.Namespace {
		return ctrl.Result{}, nil
	}
	var w agents.AgentWorkspace
	if err := c.Reader.Get(ctx, key.NamespacedName, &w); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if w.Spec.Owner.Project != c.Project || !w.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}
	var workspace core.Namespace
	if err := c.Reader.Get(ctx, client.ObjectKey{Name: c.Native.Workspace}, &workspace); err != nil {
		return again, err
	}
	if workspace.Labels["agents.paradise.dev/openshell-project"] != c.Project || !workspace.DeletionTimestamp.IsZero() {
		return again, c.status(ctx, &w, "Unavailable", w.Status.NativeID)
	}
	remote, err := c.Native.lookup(ctx, string(w.UID))
	if err != nil {
		return again, c.status(ctx, &w, "Unavailable", w.Status.NativeID)
	}
	// Confirm that the observed request is still current before issuing a native change.
	var current agents.AgentWorkspace
	if err = c.Reader.Get(ctx, key.NamespacedName, &current); err != nil {
		return again, client.IgnoreNotFound(err)
	}
	if current.UID != w.UID || current.ResourceVersion != w.ResourceVersion {
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	desired := w.Spec.Desired
	if desired == "Running" && time.Since(w.CreationTimestamp.Time) >= c.Native.MaxLifetime {
		desired = "Stopped"
	}
	phase, id := "Pending", w.Status.NativeID
	if remote == nil {
		switch {
		case desired == "Retired":
			phase = "Retired"
		case id != "":
			phase = "Missing"
		case desired == "Stopped":
			phase = "Stopped"
		default:
			err = c.Native.create(ctx, string(w.UID))
		}
	} else if id != "" && remote.ID != id {
		phase = "Missing"
	} else {
		id = remote.ID
		phase, err = c.apply(ctx, remote, desired)
	}
	if err != nil {
		phase = "Unavailable"
	}
	return again, c.status(ctx, &w, phase, id)
}
func (c Controller) apply(ctx context.Context, r *remote, desired string) (string, error) {
	phase := strings.ToLower(r.Phase)
	// OpenShell can retain a deleting record after the compute driver has
	// removed its resources. Its immutable ID can no longer be resumed.
	if phase == "deleting" {
		return "Missing", nil
	}
	if phase == "error" {
		return "Unavailable", nil
	}
	var cmd string
	switch desired {
	case "Running":
		if phase == "ready" {
			return "Running", nil
		}
		if phase == "completed" {
			return "Stopped", nil
		}
		if phase == "stopped" {
			cmd = "start"
		}
	case "Stopped", "Retired":
		// Native deletion cascades to the workspace PVC. Retain the stopped
		// native record and its storage even after this request is terminal.
		if phase == "stopped" || phase == "completed" {
			return desired, nil
		}
		if phase == "ready" {
			cmd = "stop"
		}
	}
	if cmd != "" {
		_, err := c.Native.call(ctx, cmd, r.Name)
		return "Pending", err
	}
	return "Pending", nil
}
func (c Controller) status(ctx context.Context, w *agents.AgentWorkspace, phase, id string) error {
	next := agents.WorkspaceStatus{ObservedGeneration: w.Generation, Phase: phase, NativeID: id}
	if next == w.Status {
		return nil
	}
	w.Status = next
	err := c.Client.Status().Update(ctx, w)
	if apierrors.IsConflict(err) {
		return nil
	}
	return err
}
