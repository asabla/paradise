package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func example(t *testing.T) Manifest {
	t.Helper()
	f, err := os.Open("../../examples/document-assistant.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestProfiles(t *testing.T) {
	for framework := range Frameworks() {
		t.Run(framework, func(t *testing.T) {
			m := example(t)
			m.Spec.Framework = framework
			list, err := Render(m, "tenant-demo")
			if err != nil || len(list.Items) != 4 {
				t.Fatalf("unexpected render: %v, %v", list, err)
			}
		})
	}
}

func TestRejectInvalid(t *testing.T) {
	cases := map[string]func(*Manifest){
		"mutable image":          func(m *Manifest) { m.Spec.Image = "registry.example.invalid/app:latest" },
		"CPU below minimum":      func(m *Manifest) { m.Spec.Resources.CPUMillicores = 0 },
		"CPU above maximum":      func(m *Manifest) { m.Spec.Resources.CPUMillicores = 4001 },
		"memory below minimum":   func(m *Manifest) { m.Spec.Resources.MemoryMiB = 127 },
		"replicas above maximum": func(m *Manifest) { m.Spec.Replicas = 6 },
		"unknown framework":      func(m *Manifest) { m.Spec.Framework = "unknown" },
		"invalid port":           func(m *Manifest) { m.Spec.Port = 80 },
		"invalid name":           func(m *Manifest) { m.Metadata.Name = "bad/name" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := example(t)
			change(&m)
			if m.Validate() == nil {
				t.Fatal("invalid input accepted")
			}
			if _, err := Render(m, "tenant-demo"); err == nil {
				t.Fatal("renderer accepted invalid input")
			}
		})
	}
}

func TestStrictJSON(t *testing.T) {
	raw, err := os.ReadFile("../../examples/document-assistant.json")
	if err != nil {
		t.Fatal(err)
	}
	cases := []string{
		strings.Replace(string(raw), `"replicas": 1`, `"replicas": true`, 1),
		strings.Replace(string(raw), `"replicas": 1`, `"replicas": "1"`, 1),
		strings.Replace(string(raw), `"replicas": 1`, `"replicas": 1, "privileged": true`, 1),
		string(raw) + "{}",
	}
	for _, input := range cases {
		if _, err := Parse(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted invalid JSON: %s", input)
		}
	}
}

func TestInvalidNamespace(t *testing.T) {
	if _, err := Render(example(t), "tenant/other"); err == nil {
		t.Fatal("accepted invalid namespace")
	}
}

func TestSecurityDefaults(t *testing.T) {
	list, err := Render(example(t), "tenant-demo")
	if err != nil {
		t.Fatal(err)
	}
	objects := map[string]Object{}
	for _, obj := range list.Items {
		objects[obj["kind"].(string)] = obj
		if obj["metadata"].(Object)["namespace"] != "tenant-demo" {
			t.Fatal("incorrect namespace")
		}
	}
	pod := objects["Deployment"]["spec"].(Object)["template"].(Object)["spec"].(Object)
	security := pod["securityContext"].(Object)
	c := pod["containers"].([]Object)[0]["securityContext"].(Object)
	network := objects["NetworkPolicy"]["spec"].(Object)
	if pod["automountServiceAccountToken"] != false || security["runAsNonRoot"] != true ||
		security["seccompProfile"].(Object)["type"] != "RuntimeDefault" ||
		c["allowPrivilegeEscalation"] != false || c["readOnlyRootFilesystem"] != true ||
		c["capabilities"].(Object)["drop"].([]string)[0] != "ALL" ||
		len(network["ingress"].([]Object)) != 0 || len(network["egress"].([]Object)) != 0 ||
		objects["Service"]["spec"].(Object)["type"] != "ClusterIP" {
		t.Fatal("incorrect security defaults")
	}
	raw, err := json.Marshal(list)
	if err != nil || !bytes.Contains(raw, []byte(`"egress":[]`)) {
		t.Fatalf("invalid serialized list: %s, %v", raw, err)
	}
}
