package admission

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	review "k8s.io/api/admission/v1"
	core "k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type Verifier interface {
	Verify(context.Context, string) error
}

func Handler(v Verifier) http.Handler {
	slots := make(chan struct{}, 8)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/validate" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var a review.AdmissionReview
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil || json.Unmarshal(data, &a) != nil || a.Request == nil || a.Request.UID == "" || a.APIVersion != "admission.k8s.io/v1" || a.Kind != "AdmissionReview" {
			http.Error(w, "invalid AdmissionReview", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
		defer cancel()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			err = verifyPod(ctx, a.Request, v)
		default:
			err = errors.New("artifact verifier is busy")
		}
		resp := &review.AdmissionResponse{UID: a.Request.UID, Allowed: err == nil}
		if err != nil {
			resp.Result = &meta.Status{Status: meta.StatusFailure, Code: 403, Reason: meta.StatusReasonForbidden, Message: err.Error()}
		}
		resp.AuditAnnotations = map[string]string{"decision": "verified"}
		if err != nil {
			resp.AuditAnnotations["decision"] = "denied"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(review.AdmissionReview{TypeMeta: a.TypeMeta, Response: resp})
	})
}

func verifyPod(ctx context.Context, req *review.AdmissionRequest, v Verifier) error {
	if req.Resource.Group != "" || req.Resource.Version != "v1" || req.Resource.Resource != "pods" || (req.SubResource != "" && req.SubResource != "ephemeralcontainers") || (req.Operation != review.Create && req.Operation != review.Update) {
		return errors.New("unsupported admission resource")
	}
	var pod core.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil || len(pod.Spec.Containers) == 0 {
		return errors.New("invalid Pod")
	}
	images := make(map[string]bool)
	for _, c := range pod.Spec.Containers {
		images[c.Image] = true
	}
	for _, c := range pod.Spec.InitContainers {
		images[c.Image] = true
	}
	for _, c := range pod.Spec.EphemeralContainers {
		images[c.Image] = true
	}
	for _, vol := range pod.Spec.Volumes {
		if vol.Image != nil {
			images[vol.Image.Reference] = true
		}
	}
	for image := range images {
		if err := v.Verify(ctx, image); err != nil {
			return err
		}
	}
	return nil
}
