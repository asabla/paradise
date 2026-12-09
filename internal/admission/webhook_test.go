package admission

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	review "k8s.io/api/admission/v1"
	core "k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type checkImage func(context.Context, string) error

func (f checkImage) Verify(ctx context.Context, s string) error { return f(ctx, s) }

func TestImageSources(t *testing.T) {
	pod := core.Pod{Spec: core.PodSpec{Containers: []core.Container{{Image: "runtime"}, {Image: "runtime"}},
		InitContainers: []core.Container{{Image: "init"}}, EphemeralContainers: []core.EphemeralContainer{{EphemeralContainerCommon: core.EphemeralContainerCommon{Image: "debug"}}},
		Volumes: []core.Volume{{VolumeSource: core.VolumeSource{Image: &core.ImageVolumeSource{Reference: "volume"}}}}}}
	req := review.AdmissionRequest{Resource: meta.GroupVersionResource{Version: "v1", Resource: "pods"}, Operation: review.Update, SubResource: "ephemeralcontainers"}
	var err error
	req.Object.Raw, err = json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	if err := verifyPod(context.Background(), &req, checkImage(func(_ context.Context, s string) error { seen[s]++; return nil })); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"runtime", "init", "debug", "volume"} {
		if seen[name] != 1 {
			t.Errorf("%s checked %d times", name, seen[name])
		}
		err := verifyPod(context.Background(), &req, checkImage(func(_ context.Context, s string) error {
			if name == s {
				return errors.New("unapproved")
			}
			return nil
		}))
		if err == nil {
			t.Errorf("accepted unapproved %s", name)
		}
	}
}
