package project

import (
	"context"
	"encoding/base64"
	"strings"

	agents "github.com/asabla/paradise/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type releaseEntry struct {
	Name             string `json:"name"`
	UID              string `json:"uid"`
	AgentUID         string `json:"agentUID"`
	AgentGeneration  int64  `json:"agentGeneration"`
	Framework        string `json:"framework"`
	Image            string `json:"image"`
	ProvenanceDigest string `json:"provenanceDigest"`
	ProtocolVersion  string `json:"protocolVersion"`
}
type releasePage struct {
	Items []releaseEntry `json:"items"`
	Next  string         `json:"next,omitempty"`
}

func (s Agents) releases(ctx context.Context, project, name, rawQuery string) (releasePage, error) {
	ns, err := s.Policy.Authorize(ctx, project, ReadDefinition)
	if err != nil {
		return releasePage{}, err
	}
	if len(validation.IsDNS1123Label(name)) != 0 {
		return releasePage{}, apierrors.NewNotFound(agents.GroupVersion.WithResource("agents").GroupResource(), name)
	}
	var agent agents.Agent
	if err := s.Reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &agent); err != nil {
		return releasePage{}, err
	}
	scope := strings.Join([]string{"agent-releases", project, ns, string(agent.UID), ""}, "\x00")
	options, err := pageOptions(ns, scope, rawQuery)
	if err != nil {
		return releasePage{}, err
	}
	options.FieldSelector = fields.OneTermEqualSelector("spec.agentUID", string(agent.UID))
	var records agents.AgentReleaseList
	if err := s.Reader.List(ctx, &records, &options); err != nil {
		return releasePage{}, err
	}
	page := releasePage{Items: make([]releaseEntry, 0, len(records.Items))}
	for _, r := range records.Items {
		if r.Namespace != ns || r.Spec.AgentUID != agent.UID || r.Spec.Agent != agent.Name {
			continue
		}
		page.Items = append(page.Items, releaseEntry{Name: r.Name, UID: string(r.UID), AgentUID: string(r.Spec.AgentUID), AgentGeneration: r.Spec.AgentGeneration, Framework: r.Spec.Workload.Framework, Image: r.Spec.Workload.Image, ProvenanceDigest: r.Spec.ProvenanceDigest, ProtocolVersion: r.Spec.ProtocolVersion})
	}
	if records.Continue != "" {
		page.Next = base64.RawURLEncoding.EncodeToString([]byte(scope + records.Continue))
	}
	return page, nil
}
