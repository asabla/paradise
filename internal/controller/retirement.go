package controller

import (
	"context"
	"fmt"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type retirementController struct {
	client    client.Client
	reader    client.Reader
	namespace string
}

func RegisterRetirement(mgr ctrl.Manager, namespace string) error {
	return ctrl.NewControllerManagedBy(mgr).For(&agents.AgentRetirement{}).
		Complete(&retirementController{mgr.GetClient(), mgr.GetAPIReader(), namespace})
}

func (r *retirementController) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if req.Namespace != r.namespace {
		return ctrl.Result{}, nil
	}
	var record agents.AgentRetirement
	if err := r.reader.Get(ctx, req.NamespacedName, &record); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	switch record.Status.Phase {
	case "Complete", "Rejected":
		return ctrl.Result{}, nil
	case "", "Prepared":
	default:
		return ctrl.Result{}, fmt.Errorf("unknown retirement phase %q", record.Status.Phase)
	}
	var agent agents.Agent
	target := client.ObjectKey{Namespace: record.Namespace, Name: record.Spec.Agent}
	err := r.reader.Get(ctx, target, &agent)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	same := err == nil && agent.UID == record.Spec.UID
	if record.Status.Phase == "" {
		if !same || agent.ResourceVersion != record.Spec.ResourceVersion || !agent.DeletionTimestamp.IsZero() {
			return r.finish(ctx, &record, "Rejected", "PreconditionFailed")
		}
		if agent.Status.ObservedGeneration != agent.Generation || agent.Status.RuntimeAccountUID == "" {
			return r.finish(ctx, &record, "Rejected", "RuntimeOwnershipUnobserved")
		}
		record.Status.RuntimeAccountUID = agent.Status.RuntimeAccountUID
		// Commit the identity needed for cleanup before a delete can take effect.
		return r.finish(ctx, &record, "Prepared", "OwnershipRecorded")
	}
	if record.Status.RuntimeAccountUID == "" {
		return ctrl.Result{}, fmt.Errorf("prepared retirement has no runtime account UID")
	}
	if same {
		if !agent.DeletionTimestamp.IsZero() {
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		if agent.ResourceVersion != record.Spec.ResourceVersion {
			return r.finish(ctx, &record, "Rejected", "PreconditionFailed")
		}
		err = deleteRevision(ctx, r.client, &agent, metav1.DeletePropagationOrphan)
		return ctrl.Result{RequeueAfter: time.Second}, client.IgnoreNotFound(err)
	}
	return r.cleanup(ctx, &record, target)
}

func (r *retirementController) finish(ctx context.Context, record *agents.AgentRetirement, phase, reason string) (ctrl.Result, error) {
	record.Status.Phase = phase
	record.Status.Reason = reason
	return ctrl.Result{}, r.client.Status().Update(ctx, record)
}

func deleteRevision(ctx context.Context, c client.Client, obj client.Object, propagation metav1.DeletionPropagation) error {
	uid, version := obj.GetUID(), obj.GetResourceVersion()
	return c.Delete(ctx, obj, client.Preconditions{UID: &uid, ResourceVersion: &version}, client.PropagationPolicy(propagation))
}

func runtimeMember(obj client.Object, target, account types.UID, accountName string) bool {
	// A replacement controlled by a different object must survive, even when
	// an additional owner reference still points at the old account.
	if owner := metav1.GetControllerOf(obj); owner != nil && owner.UID != target {
		return false
	}
	for _, ref := range obj.GetOwnerReferences() {
		if ref.APIVersion == "v1" && ref.Kind == "ServiceAccount" && ref.Name == accountName && ref.UID == account {
			return true
		}
	}
	return false
}

func (r *retirementController) cleanup(ctx context.Context, record *agents.AgentRetirement, key client.ObjectKey) (ctrl.Result, error) {
	// Keep the network policy and account in place until the workload is gone.
	for _, obj := range []client.Object{&apps.Deployment{}, &core.Service{}, &networking.NetworkPolicy{}} {
		if err := r.reader.Get(ctx, key, obj); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return ctrl.Result{}, err
		}
		if !runtimeMember(obj, record.Spec.UID, record.Status.RuntimeAccountUID, key.Name) {
			continue
		}
		if obj.GetDeletionTimestamp().IsZero() {
			mode := metav1.DeletePropagationOrphan
			if _, workload := obj.(*apps.Deployment); workload {
				mode = metav1.DeletePropagationForeground
			}
			if err := deleteRevision(ctx, r.client, obj, mode); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	var account core.ServiceAccount
	err := r.reader.Get(ctx, key, &account)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	if err == nil && account.UID == record.Status.RuntimeAccountUID {
		if owner := metav1.GetControllerOf(&account); owner != nil && owner.UID != record.Spec.UID {
			return r.finish(ctx, record, "Rejected", "RuntimeAccountReassigned")
		}
		if account.DeletionTimestamp.IsZero() {
			if err := deleteRevision(ctx, r.client, &account, metav1.DeletePropagationOrphan); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	return r.finish(ctx, record, "Complete", "RuntimeRemoved")
}
