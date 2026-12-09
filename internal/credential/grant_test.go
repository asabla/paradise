package credential

import (
	"encoding/json"
	"strings"
	"testing"

	core "k8s.io/api/core/v1"
	network "k8s.io/api/networking/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestGrant(t *testing.T) {
	input := `{"namespace":"alpha","agent":"assistant","uid":"8b7dd77f-0c55-4822-aed7-cfdac382e368","image":"registry.test/assistant@sha256:` + strings.Repeat("a", 64) + `","secret":"database","key":"password","destination":{"namespace":"storage","app":"postgres","port":5432}}`
	g, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	policy := g.Policy()
	data, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	var live network.NetworkPolicy
	if err := json.Unmarshal(data, &live); err != nil {
		t.Fatal(err)
	}
	mount, err := Mount(&live, g.Namespace, g.Agent, g.UID, g.Image)
	if err != nil || mount == nil || mount.Secret != "database" || mount.Key != "password" || mount.Label == "" {
		t.Fatalf("invalid mount: %+v, %v", mount, err)
	}
	for _, test := range []struct{ name, ns, agent, uid, image string }{
		{"different project", "beta", g.Agent, g.UID, g.Image},
		{"different name", g.Namespace, "other", g.UID, g.Image},
		{"replacement", g.Namespace, g.Agent, "a46b875a-e8aa-4ba7-9c00-2fd91fc6f741", g.Image},
		{"new image", g.Namespace, g.Agent, g.UID, strings.Replace(g.Image, "aaaa", "bbbb", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if m, _ := Mount(&live, test.ns, test.agent, test.uid, test.image); m != nil {
				t.Fatal("unexpected credential mount")
			}
		})
	}
	for name, change := range map[string]func(*network.NetworkPolicy){
		"all destinations": func(p *network.NetworkPolicy) { p.Spec.Egress[0].To = nil },
		"other port":       func(p *network.NetworkPolicy) { p.Spec.Egress[0].Ports[0].Port.IntVal++ },
		"UDP": func(p *network.NetworkPolicy) {
			protocol := core.ProtocolUDP
			p.Spec.Egress[0].Ports[0].Protocol = &protocol
		},
		"all sources": func(p *network.NetworkPolicy) { p.Spec.PodSelector.MatchLabels = nil },
		"unbound annotation": func(p *network.NetworkPolicy) {
			p.Annotations[annotation] = strings.Replace(input, `"password"`, `"other"`, 1)
		},
		"managed policy": func(p *network.NetworkPolicy) { p.OwnerReferences = []meta.OwnerReference{{Name: "agent"}} },
	} {
		t.Run(name, func(t *testing.T) {
			p := live.DeepCopy()
			change(p)
			if m, err := Mount(p, g.Namespace, g.Agent, g.UID, g.Image); m != nil || err == nil {
				t.Fatal("accepted inconsistent policy")
			}
		})
	}
	for _, invalid := range []string{
		strings.Replace(input, `"key":"password"`, `"key":"password","key":"other"`, 1),
		strings.Replace(input, `"port":5432`, `"port":0`, 1),
		strings.Replace(input, `"secret":"database"`, `"secret":"beta/database"`, 1),
		strings.Replace(input, `"app":"postgres"`, `"app":""`, 1),
		strings.Replace(input, `"app":"postgres"`, `"app":"postgres","ip":"0.0.0.0"`, 1),
	} {
		if _, err := Parse([]byte(invalid)); err == nil {
			t.Fatal("accepted invalid grant")
		}
	}
}
