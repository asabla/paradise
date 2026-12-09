package v1alpha1_test

import (
	"os"
	"testing"

	api "github.com/asabla/paradise/api/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
)

func TestReleasedManifestRoundTrip(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := api.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	codecs := serializer.NewCodecFactory(scheme, serializer.EnableStrict)
	input, err := os.ReadFile("../../internal/contract/testdata/v1alpha1/document-assistant.json")
	if err != nil {
		t.Fatal(err)
	}
	object, gvk, err := codecs.UniversalDeserializer().Decode(input, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	agent := object.(*api.Agent)
	if *gvk != api.GroupVersion.WithKind("Agent") || agent.Name != "document-assistant" {
		t.Fatalf("unexpected identity: %v %s", gvk, agent.Name)
	}
	encoded, err := runtime.Encode(codecs.LegacyCodec(api.GroupVersion), agent)
	if err != nil {
		t.Fatal(err)
	}
	copy, _, err := codecs.UniversalDeserializer().Decode(encoded, nil, nil)
	if err != nil || copy.(*api.Agent).Spec != agent.Spec {
		t.Fatalf("spec did not round trip: %v", err)
	}
}
