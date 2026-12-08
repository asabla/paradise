package contract

import (
	"os"
	"testing"
)

// Keep the released input separate from the editable getting-started example.
func TestFoundationV1Alpha1Compatibility(t *testing.T) {
	f, err := os.Open("testdata/v1alpha1/document-assistant.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	agent, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	list, err := Render(agent, "compatibility-test")
	if err != nil {
		t.Fatal(err)
	}
	if list.APIVersion != "v1" || list.Kind != "List" {
		t.Fatalf("unexpected render envelope: %s %s", list.APIVersion, list.Kind)
	}
	expected := map[string]string{
		"ServiceAccount": "v1",
		"NetworkPolicy":  "networking.k8s.io/v1",
		"Deployment":     "apps/v1",
		"Service":        "v1",
	}
	for _, resource := range list.Items {
		kind, ok := resource["kind"].(string)
		version, exists := expected[kind]
		if !ok || !exists || resource["apiVersion"] != version {
			t.Fatalf("unexpected resource: %v %v", resource["apiVersion"], kind)
		}
		meta, ok := resource["metadata"].(Object)
		if !ok || meta["namespace"] != "compatibility-test" || meta["name"] != "document-assistant" {
			t.Fatalf("unexpected identity for %s: %v", kind, meta)
		}
		delete(expected, kind)
	}
	if len(expected) != 0 {
		t.Fatalf("missing resources: %v", expected)
	}
}
