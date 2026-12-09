// Package controller reconciles a namespaced Agent with its owned Kubernetes resources.
package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/credential"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/workqueue"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	runtimecontroller "sigs.k8s.io/controller-runtime/pkg/controller"
)

const fieldManager = "paradise-controller"

var errForeign = errors.New("dependent belongs to another owner")

type reconciler struct {
	client           client.Client
	reader           client.Reader
	namespace        string
	credentialGrants bool
}

func Register(mgr ctrl.Manager, namespace string, credentialGrants bool) error {
	return ctrl.NewControllerManagedBy(mgr).For(&agents.Agent{}).
		Owns(&core.ServiceAccount{}).Owns(&networking.NetworkPolicy{}).
		Owns(&apps.Deployment{}).Owns(&core.Service{}).
		WithOptions(runtimecontroller.Options{
			MaxConcurrentReconciles: 2,
			RateLimiter:             workqueue.NewTypedItemExponentialFailureRateLimiter[ctrl.Request](time.Second, 30*time.Second),
		}).Complete(&reconciler{mgr.GetClient(), mgr.GetAPIReader(), namespace, credentialGrants})
}

func (r *reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if req.Namespace != r.namespace {
		return ctrl.Result{}, nil
	}
	var agent agents.Agent
	if err := r.reader.Get(ctx, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !agent.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	manifest := contract.Manifest{APIVersion: contract.APIVersion, Kind: "Agent", Metadata: contract.Metadata{Name: agent.Name}, Spec: agent.Spec}
	grant, grantErr := r.credential(ctx, &agent)
	desired, err := contract.RenderOwned(manifest, agent.Namespace, string(agent.UID), grant)
	if err != nil {
		return ctrl.Result{}, r.status(ctx, &agent, "", false, "InvalidSpec", err.Error())
	}
	owner := metav1.NewControllerRef(&agent, agents.GroupVersion.WithKind("Agent"))
	// Background garbage collection is sufficient. The controller needs no finalizer permission.
	owner.BlockOwnerDeletion = nil
	var deployment apps.Deployment
	var account metav1.OwnerReference
	for _, item := range desired.Items {
		refs := []metav1.OwnerReference{*owner}
		if item["kind"] != "ServiceAccount" {
			if account.UID == "" {
				return ctrl.Result{}, errors.New("runtime account must be reconciled before workload dependents")
			}
			refs = append(refs, account)
		}
		applied, err := r.sync(ctx, item, refs)
		if err != nil {
			if apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) {
				// A second reconciler won the optimistic write. Re-read before
				// changing the last successful ownership or readiness observation.
				return ctrl.Result{}, err
			}
			reason := "ReconcileError"
			if errors.Is(err, errForeign) {
				reason = "OwnershipConflict"
			}
			statusErr := r.status(ctx, &agent, "", false, reason, fmt.Sprintf("Cannot reconcile %s %s", item["kind"], agent.Name))
			return ctrl.Result{}, errors.Join(err, statusErr)
		}
		if applied.GetKind() == "ServiceAccount" {
			account = metav1.OwnerReference{APIVersion: "v1", Kind: "ServiceAccount", Name: applied.GetName(), UID: applied.GetUID()}
		}
		if applied.GetKind() == "Deployment" {
			// Evaluate the status returned by this exact write, including its workload generation.
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(applied.Object, &deployment); err != nil {
				return ctrl.Result{}, err
			}
		}
	}
	if grantErr != nil {
		// Reconcile the unprivileged Pod template even if the policy cannot be verified.
		return ctrl.Result{}, errors.Join(grantErr, r.status(ctx, &agent, account.UID, false, "CredentialGrantInvalid", "Cannot verify the operator credential grant"))
	}
	replicas := int32(agent.Spec.ServiceReplicas())
	settled := controlledBy(&deployment, *owner) && deployment.DeletionTimestamp.IsZero() &&
		deployment.Spec.Replicas != nil && *deployment.Spec.Replicas == replicas &&
		deployment.Status.ObservedGeneration == deployment.Generation &&
		deployment.Status.Replicas == replicas && deployment.Status.UpdatedReplicas == deployment.Status.Replicas &&
		deployment.Status.AvailableReplicas == deployment.Status.Replicas && deployment.Status.ReadyReplicas == deployment.Status.Replicas
	if agent.Spec.Suspended {
		if settled && (deployment.Status.TerminatingReplicas == nil || *deployment.Status.TerminatingReplicas == 0) {
			return ctrl.Result{RequeueAfter: time.Minute}, r.status(ctx, &agent, account.UID, false, "Suspended", "Service scaled to zero")
		}
		return ctrl.Result{RequeueAfter: 2 * time.Second}, r.status(ctx, &agent, account.UID, false, "Suspending", "Waiting for service scale-down")
	}
	if !settled {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, r.status(ctx, &agent, account.UID, false, "Progressing", "Waiting for the current workload generation to become ready")
	}
	return ctrl.Result{RequeueAfter: time.Minute}, r.status(ctx, &agent, account.UID, true, "Available", "All requested replicas passed the health probe")
}

func (r *reconciler) credential(ctx context.Context, agent *agents.Agent) (*contract.CredentialMount, error) {
	if !r.credentialGrants {
		return nil, nil
	}
	var policy networking.NetworkPolicy
	uid := string(agent.UID)
	err := r.reader.Get(ctx, client.ObjectKey{Namespace: agent.Namespace, Name: credential.PolicyName(uid)}, &policy)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return credential.Mount(&policy, agent.Namespace, agent.Name, uid, agent.Spec.Image)
}

func controlledBy(obj metav1.Object, owner metav1.OwnerReference) bool {
	ref := metav1.GetControllerOf(obj)
	return ref != nil && ref.UID == owner.UID && ref.Name == owner.Name && ref.Kind == owner.Kind && ref.APIVersion == owner.APIVersion
}

func (r *reconciler) sync(ctx context.Context, item contract.Object, owners []metav1.OwnerReference) (*unstructured.Unstructured, error) {
	// Use the same JSON representation as the CLI. Unstructured normalizes numbers for Kubernetes.
	raw, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	var desired unstructured.Unstructured
	if err := desired.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	desired.SetOwnerReferences(owners)
	var live unstructured.Unstructured
	live.SetGroupVersionKind(desired.GroupVersionKind())
	key := client.ObjectKeyFromObject(&desired)
	err = r.reader.Get(ctx, key, &live)
	if apierrors.IsNotFound(err) {
		// Create fails on a simultaneous create. Applying directly could adopt that object.
		return &desired, r.client.Create(ctx, &desired, client.FieldOwner(fieldManager))
	}
	if err != nil {
		return nil, err
	}
	if !controlledBy(&live, owners[0]) {
		return nil, fmt.Errorf("%w: %s %s", errForeign, desired.GetKind(), key)
	}
	if !live.GetDeletionTimestamp().IsZero() {
		return nil, fmt.Errorf("%s %s is terminating", desired.GetKind(), key)
	}
	// An intervening replacement or ownership change invalidates this exact update.
	desired.SetUID(live.GetUID())
	desired.SetResourceVersion(live.GetResourceVersion())
	return &desired, r.client.Apply(ctx, client.ApplyConfigurationFromUnstructured(&desired), client.FieldOwner(fieldManager), client.ForceOwnership)
}

func (r *reconciler) status(ctx context.Context, agent *agents.Agent, account types.UID, ready bool, reason, message string) error {
	previous := agent.DeepCopy().Status
	agent.Status.RuntimeAccountUID = account
	condition := metav1.ConditionFalse
	agent.Status.SupportedCapabilities = nil
	if ready {
		condition = metav1.ConditionTrue
		agent.Status.SupportedCapabilities = []agents.Capability{agents.CapabilityHealth}
	}
	agent.Status.ObservedGeneration = agent.Generation
	meta.SetStatusCondition(&agent.Status.Conditions, metav1.Condition{Type: "Ready", Status: condition, Reason: reason, Message: message, ObservedGeneration: agent.Generation})
	if equality.Semantic.DeepEqual(previous, agent.Status) {
		return nil
	}
	// Update includes the original resourceVersion, including when a newer spec arrived.
	return r.client.Status().Update(ctx, agent)
}
