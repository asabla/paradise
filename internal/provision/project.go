// Package provision installs the workload boundaries in one project namespace.
package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"
	strictjson "sigs.k8s.io/json"
)

const projectLabel = "agents.paradise.dev/project"
const readyLabel = "agents.paradise.dev/provisioned"
const fieldManager = "paradise-project-provisioner"

// ReadQuota accepts Kubernetes hard resource names and quantities. A missing
// limit is left to the operator; no resource budget is chosen by the platform.
func ReadQuota(r io.Reader) (core.ResourceList, error) {
	data, err := io.ReadAll(io.LimitReader(r, 65537))
	if err != nil || len(data) > 65536 {
		return nil, errors.New("unreadable or oversized quota")
	}
	var raw map[string]string
	problems, err := strictjson.UnmarshalStrict(data, &raw)
	if err != nil || len(problems) != 0 || len(raw) == 0 {
		return nil, errors.New("quota must be a nonempty object mapping resources to quantities")
	}
	hard := core.ResourceList{}
	for name, value := range raw {
		q, err := resource.ParseQuantity(value)
		if name == "" || err != nil || q.Sign() < 0 {
			return nil, fmt.Errorf("invalid quota for %q", name)
		}
		hard[core.ResourceName(name)] = q
	}
	return hard, nil
}

func Project(ctx context.Context, k kubernetes.Interface, project, name string, quota core.ResourceList) error {
	if name == "default" || strings.HasPrefix(name, "kube-") {
		return fmt.Errorf("cannot provision system namespace %q", name)
	}
	// The bindings are installed cluster-wide by the administrator. The actual
	// admission decisions are also tested below before opening a new namespace.
	for _, policy := range []string{"project-pods.agents.paradise.dev", "project-token-secrets.agents.paradise.dev"} {
		binding, err := k.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings().Get(ctx, policy, metav1.GetOptions{})
		if err != nil || binding.Spec.PolicyName != policy {
			return fmt.Errorf("install config/tenancy/admission.yaml before provisioning %s", name)
		}
	}
	labels := map[string]string{projectLabel: project, readyLabel: "false"}
	for _, mode := range []string{"enforce", "warn", "audit"} {
		labels["pod-security.kubernetes.io/"+mode] = "restricted"
		labels["pod-security.kubernetes.io/"+mode+"-version"] = "v1.37"
	}
	namespaces := k.CoreV1().Namespaces()
	ns, err := namespaces.Create(ctx, &core.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		ns, err = namespaces.Get(ctx, name, metav1.GetOptions{})
	}
	if err != nil {
		return err
	}
	if ns.Labels[projectLabel] != project || !ns.DeletionTimestamp.IsZero() {
		return fmt.Errorf("namespace %q is terminating or belongs to a different owner", name)
	}
	for key, desired := range labels {
		if key != readyLabel && ns.Labels[key] != desired {
			return fmt.Errorf("namespace %q has conflicting label %s", name, key)
		}
	}
	// Server-side apply retains unrelated metadata and reports conflicting
	// manager changes. The default ServiceAccount is created by Kubernetes.
	opts := metav1.PatchOptions{FieldManager: fieldManager}
	meta := func(resource string) map[string]string { return map[string]string{"name": resource, "namespace": name} }
	policy := map[string]any{
		"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": meta("paradise-default-deny"),
		"spec": map[string]any{"podSelector": map[string]string{}, "policyTypes": []string{"Ingress", "Egress"}, "ingress": []any{}, "egress": []any{}},
	}
	data, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	applied, err := k.NetworkingV1().NetworkPolicies(name).Patch(ctx, "paradise-default-deny", types.ApplyPatchType, data, opts)
	if err != nil {
		return err
	}
	if len(applied.Spec.Ingress) != 0 || len(applied.Spec.Egress) != 0 || !equality.Semantic.DeepEqual(applied.Spec.PodSelector, metav1.LabelSelector{}) {
		return errors.New("namespace network policy does not isolate all workloads")
	}
	for _, account := range []string{"default", "paradise-job"} {
		data, err = json.Marshal(map[string]any{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": meta(account), "automountServiceAccountToken": false})
		if err != nil {
			return err
		}
		if _, err = k.CoreV1().ServiceAccounts(name).Patch(ctx, account, types.ApplyPatchType, data, opts); err != nil {
			return err
		}
	}
	data, err = json.Marshal(map[string]any{"apiVersion": "v1", "kind": "ResourceQuota", "metadata": meta("paradise-project"), "spec": core.ResourceQuotaSpec{Hard: quota}})
	if err != nil {
		return err
	}
	quotas := k.CoreV1().ResourceQuotas(name)
	if _, err = quotas.Patch(ctx, "paradise-project", types.ApplyPatchType, data, opts); err != nil {
		return err
	}
	err = wait.PollUntilContextTimeout(ctx, 2*time.Second, 7*time.Minute, true, func(ctx context.Context) (bool, error) {
		q, err := quotas.Get(ctx, "paradise-project", metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		for resource, limit := range quota {
			effective, ok := q.Status.Hard[resource]
			if !ok || effective.Cmp(limit) != 0 {
				return false, nil
			}
			if _, ok := q.Status.Used[resource]; !ok {
				return false, nil
			}
		}
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("wait for namespace quota accounting: %w", err)
	}
	if err = verifyAdmission(ctx, k, name); err != nil {
		return err
	}
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		current, err := namespaces.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if current.UID != ns.UID || current.Labels[projectLabel] != project || !current.DeletionTimestamp.IsZero() {
			return errors.New("namespace was replaced or changed during provisioning")
		}
		for key, want := range labels {
			if key != readyLabel && current.Labels[key] != want {
				return fmt.Errorf("namespace protection changed: %s", key)
			}
		}
		if current.Labels[readyLabel] == "true" {
			return nil
		}
		current.Labels[readyLabel] = "true"
		_, err = namespaces.Update(ctx, current, metav1.UpdateOptions{})
		return err
	})
}

func verifyAdmission(ctx context.Context, k kubernetes.Interface, ns string) error {
	// Dry runs verify actual enforcement, including binding selectors and Deny
	// actions. Success from an unrelated admission rule cannot open the namespace.
	dry := metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}}
	on := true
	off := false
	pod := &core.Pod{ObjectMeta: metav1.ObjectMeta{GenerateName: "project-admission-check-"}, Spec: core.PodSpec{
		AutomountServiceAccountToken: &on,
		SecurityContext:              &core.PodSecurityContext{RunAsNonRoot: &on, SeccompProfile: &core.SeccompProfile{Type: core.SeccompProfileTypeRuntimeDefault}},
		Containers: []core.Container{{Name: "check", Image: "example.invalid/project-check", SecurityContext: &core.SecurityContext{
			AllowPrivilegeEscalation: &off, Capabilities: &core.Capabilities{Drop: []core.Capability{"ALL"}},
		}, Resources: core.ResourceRequirements{Requests: core.ResourceList{core.ResourceCPU: resource.MustParse("1m"), core.ResourceMemory: resource.MustParse("1Mi")}, Limits: core.ResourceList{core.ResourceCPU: resource.MustParse("1m"), core.ResourceMemory: resource.MustParse("1Mi")}}}},
	}}
	_, err := k.CoreV1().Pods(ns).Create(ctx, pod, dry)
	if err == nil || !strings.Contains(err.Error(), "explicitly disable Kubernetes token mounting") {
		return errors.New("project Pod admission is not enforcing the token boundary")
	}
	secret := &core.Secret{ObjectMeta: metav1.ObjectMeta{GenerateName: "project-admission-check-", Annotations: map[string]string{core.ServiceAccountNameKey: "default"}}, Type: core.SecretTypeServiceAccountToken}
	_, err = k.CoreV1().Secrets(ns).Create(ctx, secret, dry)
	if err == nil || !strings.Contains(err.Error(), "project-token-secrets.agents.paradise.dev") {
		return errors.New("project Secret admission is not enforcing the token boundary")
	}
	return nil
}
