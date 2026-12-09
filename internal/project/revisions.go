package project

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"

	agents "github.com/asabla/paradise/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Deployment revision numbers can change on rollback. The ReplicaSet UID
// identifies the observed object; neither field is a promotion attestation.
type workloadRevision struct {
	UID           string `json:"uid"`
	Revision      *int64 `json:"revision"`
	Image         string `json:"image"`
	ReadyReplicas *int32 `json:"readyReplicas"`
}
type revisionPage struct {
	Items []workloadRevision `json:"items"`
	Next  string             `json:"next,omitempty"`
}

func controlledBy(child, parent metav1.Object, kind, apiVersion string) bool {
	ref := metav1.GetControllerOf(child)
	return ref != nil && ref.UID == parent.GetUID() && ref.Name == parent.GetName() && ref.Kind == kind && ref.APIVersion == apiVersion
}
func (s Agents) Revisions(ctx context.Context, project, name, rawQuery string) (revisionPage, error) {
	ns, err := s.Policy.Authorize(ctx, project, ReadStatus)
	if err != nil {
		return revisionPage{}, err
	}
	if len(validation.IsDNS1123Label(name)) != 0 {
		return revisionPage{}, apierrors.NewNotFound(agents.GroupVersion.WithResource("agents").GroupResource(), name)
	}
	key := client.ObjectKey{Namespace: ns, Name: name}
	var agent agents.Agent
	if err = s.Reader.Get(ctx, key, &agent); err != nil {
		return revisionPage{}, err
	}
	var deployment appsv1.Deployment
	err = s.Reader.Get(ctx, key, &deployment)
	if err != nil && !apierrors.IsNotFound(err) {
		return revisionPage{}, err
	}
	scope := strings.Join([]string{"workload-revisions", project, ns, string(agent.UID), string(deployment.UID), ""}, "\x00")
	options, err := pageOptions(ns, scope, rawQuery)
	if err != nil {
		return revisionPage{}, err
	}
	page := revisionPage{Items: []workloadRevision{}}
	if !controlledBy(&deployment, &agent, "Agent", agents.GroupVersion.String()) {
		return page, nil
	}
	options.LabelSelector = labels.SelectorFromSet(labels.Set{"agents.paradise.dev/uid": string(agent.UID)})
	var sets appsv1.ReplicaSetList
	if err = s.Reader.List(ctx, &sets, &options); err != nil {
		return revisionPage{}, err
	}
	for i := range sets.Items {
		rs := &sets.Items[i]
		if !controlledBy(rs, &deployment, "Deployment", appsv1.SchemeGroupVersion.String()) {
			continue
		}
		for _, c := range rs.Spec.Template.Spec.Containers {
			if c.Name != "runtime" {
				continue
			}
			item := workloadRevision{UID: string(rs.UID), Image: c.Image}
			if rev, err := strconv.ParseInt(rs.Annotations["deployment.kubernetes.io/revision"], 10, 64); err == nil && rev > 0 {
				item.Revision = &rev
			}
			if rs.DeletionTimestamp == nil && rs.Generation > 0 && rs.Generation == rs.Status.ObservedGeneration {
				item.ReadyReplicas = &rs.Status.ReadyReplicas
			}
			page.Items = append(page.Items, item)
			break
		}
	}
	if sets.Continue != "" {
		page.Next = base64.RawURLEncoding.EncodeToString([]byte(scope + sets.Continue))
	}
	return page, nil
}
