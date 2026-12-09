// Package evaljob schedules indexed, tokenless offline evaluations in a dedicated namespace.
package evaljob

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/contract"
	digest "github.com/opencontainers/go-digest"
	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

//go:embed pod.yaml
var template []byte

type Config struct {
	Namespace, Observer, Proof string
	Parallelism, Retries       int32
	Deadline, CaseTimeout      time.Duration
}

func (cfg Config) Job(r evaluation.Receipt, proof admission.Evidence) (*batch.Job, error) {
	bundle, err := digest.Parse(r.BundleDigest)
	if err != nil || bundle.Algorithm() != digest.SHA256 || !contract.ValidImage(r.Candidate) {
		return nil, errors.New("invalid evaluation receipt")
	}
	if !contract.ValidImage(cfg.Observer) || r.Candidate != proof.Image || cfg.Proof == "" || proof.ProvenanceDigest != cfg.Proof || r.Cases < 1 || r.Cases > 1000 || cfg.Parallelism < 1 || cfg.Parallelism > 32 || cfg.Retries < 0 || cfg.Retries > 3 || cfg.CaseTimeout < time.Second || cfg.Deadline < cfg.CaseTimeout || cfg.Deadline > 24*time.Hour {
		return nil, errors.New("invalid execution limits or verified artifact")
	}
	var j batch.Job
	if err := yaml.UnmarshalStrict(template, &j); err != nil {
		return nil, err
	}
	j.Namespace = cfg.Namespace
	evidence, err := json.Marshal(proof)
	if err != nil {
		return nil, err
	}
	j.Annotations = map[string]string{"agents.paradise.dev/evaluation-bundle": r.BundleDigest, "agents.paradise.dev/evaluation-artifact": string(evidence)}
	size := int32(r.Cases)
	seconds := int64(cfg.Deadline / time.Second)
	j.Spec.Parallelism = &cfg.Parallelism
	j.Spec.Completions = &size
	j.Spec.BackoffLimitPerIndex = &cfg.Retries
	j.Spec.ActiveDeadlineSeconds = &seconds
	pod := &j.Spec.Template.Spec
	pod.InitContainers[1].Image = r.Candidate
	pod.Containers[0].Image = cfg.Observer
	pod.Containers[0].Args = []string{"--bundle-digest", r.BundleDigest, "--candidate", r.Candidate, "--timeout", cfg.CaseTimeout.String()}
	for i := range pod.Volumes {
		if pod.Volumes[i].Name == "bundle" {
			pod.Volumes[i].Secret.SecretName = "eval-" + bundle.Encoded()[:40]
		}
	}
	return &j, nil
}

// VerifyIsolation checks the existing operator-owned namespace. Tenant accounts
// must not have permission to change RBAC, network policies or quotas there.
func VerifyIsolation(ctx context.Context, c client.Client, ns string) error {
	var n core.Namespace
	if err := c.Get(ctx, client.ObjectKey{Name: ns}, &n); err != nil {
		return err
	}
	if n.Labels["agents.paradise.dev/evaluation"] != "offline" || n.Labels["pod-security.kubernetes.io/enforce"] != "restricted" || !n.DeletionTimestamp.IsZero() {
		return errors.New("dedicated restricted evaluation namespace required")
	}
	var list networking.NetworkPolicyList
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return err
	}
	ingress, egress := false, false
	for _, p := range list.Items {
		if len(p.Spec.Egress) > 0 || len(p.Spec.Ingress) > 0 {
			return errors.New("offline namespace contains network allowances")
		}
		if len(p.Spec.PodSelector.MatchLabels)+len(p.Spec.PodSelector.MatchExpressions) != 0 {
			continue
		}
		for _, typ := range p.Spec.PolicyTypes {
			ingress = ingress || typ == networking.PolicyTypeIngress
			egress = egress || typ == networking.PolicyTypeEgress
		}
	}
	if !ingress || !egress {
		return errors.New("offline namespace requires ingress and egress isolation")
	}
	var quotas core.ResourceQuotaList
	if err := c.List(ctx, &quotas, client.InNamespace(ns)); err != nil {
		return err
	}
	for _, q := range quotas.Items {
		if len(q.Spec.Scopes) > 0 || q.Spec.ScopeSelector != nil {
			continue
		}
		count := q.Status.Hard["count/jobs.batch"]
		pods := q.Status.Hard[core.ResourcePods]
		if count.Sign() > 0 && pods.Sign() > 0 {
			return nil
		}
	}
	return errors.New("effective namespace quota for Jobs and Pods required")
}

type CaseEvidence struct {
	Index            int    `json:"index"`
	PodUID           string `json:"podUID"`
	CandidateImageID string `json:"candidateImageID"`
	ObserverImageID  string `json:"observerImageID"`
	Exit             int32  `json:"exitCode"`
}
type Run struct {
	JobUID   string             `json:"jobUID"`
	State    string             `json:"state"`
	Artifact admission.Evidence `json:"artifact"`
	Attempts []CaseEvidence     `json:"attempts"`
	Results  evaluation.Results `json:"results"`
}

func ownedJob(ctx context.Context, c client.Client, key client.ObjectKey, uid string) (*batch.Job, error) {
	var j batch.Job
	if err := c.Get(ctx, key, &j); err != nil {
		return nil, err
	}
	if uid == "" || string(j.UID) != uid || j.Annotations["agents.paradise.dev/evaluation-bundle"] == "" || j.Spec.CompletionMode == nil || *j.Spec.CompletionMode != batch.IndexedCompletion {
		return nil, errors.New("evaluation job identity mismatch")
	}
	return &j, nil
}
func Cancel(ctx context.Context, c client.Client, key client.ObjectKey, uid string) error {
	j, err := ownedJob(ctx, c, key, uid)
	if err != nil {
		return err
	}
	for _, q := range j.Status.Conditions {
		if (q.Type == batch.JobComplete || q.Type == batch.JobFailed) && q.Status == core.ConditionTrue {
			return errors.New("evaluation already finished")
		}
	}
	if j.Spec.Suspend != nil && *j.Spec.Suspend {
		return nil
	}
	yes := true
	j.Spec.Suspend = &yes
	return c.Update(ctx, j)
}
func terminal(j *batch.Job) string {
	for _, q := range j.Status.Conditions {
		if q.Status == core.ConditionTrue {
			switch q.Type {
			case batch.JobComplete:
				return "completed"
			case batch.JobFailed:
				return "failed"
			}
		}
	}
	if j.Spec.Suspend != nil && *j.Spec.Suspend {
		return "cancelled"
	}
	return "running"
}
func containerStatus(items []core.ContainerStatus, name string) (core.ContainerStatus, error) {
	for _, s := range items {
		if s.Name == name {
			return s, nil
		}
	}
	return core.ContainerStatus{}, fmt.Errorf("container %s has no observed status", name)
}
func owns(j *batch.Job, p *core.Pod) bool { return metav1.IsControlledBy(p, j) }
