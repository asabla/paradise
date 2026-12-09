// Package credential binds one operator-approved Secret key and egress destination to an Agent revision.
package credential

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/asabla/paradise/internal/contract"
	"github.com/google/uuid"
	core "k8s.io/api/core/v1"
	network "k8s.io/api/networking/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
	strictjson "sigs.k8s.io/json"
)

const annotation = "agents.paradise.dev/credential-grant-v1"

type Grant struct {
	Namespace   string `json:"namespace"`
	Agent       string `json:"agent"`
	UID         string `json:"uid"`
	Image       string `json:"image"`
	Secret      string `json:"secret"`
	Key         string `json:"key"`
	Destination struct {
		Namespace string `json:"namespace"`
		App       string `json:"app"`
		Port      int32  `json:"port"`
	} `json:"destination"`
}

func Parse(data []byte) (Grant, error) {
	var g Grant
	problems, err := strictjson.UnmarshalStrict(data, &g)
	uid, parseErr := uuid.Parse(g.UID)
	if err != nil || len(problems) != 0 || parseErr != nil || uid == uuid.Nil || uid.String() != g.UID ||
		len(validation.IsDNS1123Label(g.Namespace)) != 0 || len(validation.IsDNS1123Label(g.Agent)) != 0 ||
		!contract.ValidImage(g.Image) || len(validation.IsDNS1123Subdomain(g.Secret)) != 0 || len(validation.IsConfigMapKey(g.Key)) != 0 ||
		len(validation.IsDNS1123Label(g.Destination.Namespace)) != 0 || g.Destination.App == "" || len(validation.IsValidLabelValue(g.Destination.App)) != 0 ||
		g.Destination.Port < 1 || g.Destination.Port > 65535 {
		return Grant{}, errors.New("invalid credential grant")
	}
	return g, nil
}

func PolicyName(uid string) string { return "credential-" + uid }

func (g Grant) Policy() *network.NetworkPolicy {
	data, _ := json.Marshal(g) // Grant contains only JSON scalars.
	digest := sha256.Sum256(data)
	labels := map[string]string{"agents.paradise.dev/uid": g.UID, contract.CredentialLabel: hex.EncodeToString(digest[:16])}
	port := intstr.FromInt32(g.Destination.Port)
	protocol := core.ProtocolTCP
	return &network.NetworkPolicy{
		TypeMeta:   meta.TypeMeta{APIVersion: "networking.k8s.io/v1", Kind: "NetworkPolicy"},
		ObjectMeta: meta.ObjectMeta{Name: PolicyName(g.UID), Namespace: g.Namespace, Annotations: map[string]string{annotation: string(data)}},
		Spec: network.NetworkPolicySpec{PodSelector: meta.LabelSelector{MatchLabels: labels}, PolicyTypes: []network.PolicyType{network.PolicyTypeEgress},
			Egress: []network.NetworkPolicyEgressRule{{Ports: []network.NetworkPolicyPort{{Protocol: &protocol, Port: &port}},
				To: []network.NetworkPolicyPeer{{NamespaceSelector: &meta.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": g.Destination.Namespace}}, PodSelector: &meta.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": g.Destination.App}}}},
			}},
		},
	}
}

// Mount requires the live NetworkPolicy to express exactly the approved grant.
// A policy for an earlier image can stay installed while a new image rolls out.
func Mount(p *network.NetworkPolicy, namespace, agent, uid, image string) (*contract.CredentialMount, error) {
	g, err := Parse([]byte(p.Annotations[annotation]))
	if err != nil {
		return nil, err
	}
	expected := g.Policy()
	if p.Namespace != namespace || g.Namespace != namespace || g.Agent != agent || g.UID != uid || p.Name != expected.Name ||
		len(p.OwnerReferences) != 0 || !p.DeletionTimestamp.IsZero() || !reflect.DeepEqual(expected.Spec, p.Spec) {
		return nil, errors.New("credential grant policy does not match its approved binding")
	}
	if g.Image != image {
		return nil, nil
	}
	return &contract.CredentialMount{Label: expected.Spec.PodSelector.MatchLabels[contract.CredentialLabel], Secret: g.Secret, Key: g.Key}, nil
}
