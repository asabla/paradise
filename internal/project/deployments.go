package project

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/contract"
	"github.com/google/uuid"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	strict "sigs.k8s.io/json"
)

type Deployments struct {
	Project string
	Policy  *Policy
	Client  client.Client
	Audit   *audit.Store
	Trust   admission.Trust
}

func (s Deployments) Register(mux *http.ServeMux) {
	mux.Handle("PUT /v1/projects/{project}/agents/{agent}/deployment", s)
}

func (s Deployments) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	name, p := r.PathValue("agent"), r.PathValue("project")
	create := r.Header.Get("If-None-Match") == "*"
	op := Update
	action := "agent.update"
	if create {
		op = Submit
		action = "agent.submit"
	}
	target := audit.Target{Project: auditName(p), Agent: auditName(name), RequestID: uuid.NewString()}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Request-ID", target.RequestID)
	record := func(result string) error {
		ack, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		return s.Audit.RecordAction(ack, action, target, result)
	}
	reply := func(status int, result, code string, body map[string]any) {
		if err := record(result); err != nil {
			status, code, body = 503, "audit_unavailable", nil
		}
		if body == nil {
			body = map[string]any{}
		}
		body["code"] = code
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	ns, err := s.Policy.Authorize(ctx, p, op)
	if p != s.Project || errors.Is(err, ErrDenied) {
		reply(403, "denied", "project_access_denied", nil)
		return
	}
	if err != nil {
		reply(503, "unavailable", "policy_unavailable", nil)
		return
	}
	dry := r.URL.RawQuery == "dryRun=true"
	uid, match := r.Header.Get("X-Agent-UID"), r.Header.Get("If-Match")
	if (r.URL.RawQuery != "" && !dry) || strings.HasPrefix(name, "rel-") || (create && (uid != "" || match != "")) || (!create && (r.Header.Get("If-None-Match") != "" || uid == "" || len(match) < 3 || match[0] != '"' || match[len(match)-1] != '"')) {
		reply(400, "invalid", "invalid_preconditions", nil)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	var manifest contract.Manifest
	if err != nil {
		reply(413, "invalid", "request_too_large", nil)
		return
	}
	issues, err := strict.UnmarshalStrict(raw, &manifest)
	if err != nil || len(issues) != 0 || manifest.Validate() != nil || manifest.Metadata.Name != name {
		reply(400, "invalid", "invalid_manifest", nil)
		return
	}
	obj := agents.Agent{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
	if !create {
		err = s.Client.Get(ctx, client.ObjectKeyFromObject(&obj), &obj)
		if apierrors.IsNotFound(err) {
			reply(404, "conflict", "agent_not_found", nil)
			return
		}
		if err != nil {
			reply(503, "unavailable", "storage_unavailable", nil)
			return
		}
		target.UID, target.ResourceVersion = string(obj.UID), obj.ResourceVersion
		if uid != target.UID || match != `"`+target.ResourceVersion+`"` || obj.DeletionTimestamp != nil || len(obj.OwnerReferences) != 0 || obj.Labels["agents.paradise.dev/release-uid"] != "" {
			reply(409, "conflict", "agent_changed", nil)
			return
		}
	}
	if (create && manifest.Spec.Suspended) || (!create && manifest.Spec.Suspended != obj.Spec.Suspended) {
		reply(403, "denied", "lifecycle_operation_required", nil)
		return
	}
	evidence, err := s.Trust.Evidence(ctx, manifest.Spec.Image, "")
	if err != nil {
		reply(422, "denied", "artifact_unverified", nil)
		return
	}
	if expected := r.Header.Get("X-Paradise-Expected-Provenance"); expected != "" && expected != evidence.ProvenanceDigest {
		reply(409, "conflict", "artifact_evidence_changed", nil)
		return
	}
	if current, err := s.Policy.Authorize(ctx, p, op); err != nil || current != ns {
		if err != nil && !errors.Is(err, ErrDenied) {
			reply(503, "unavailable", "policy_unavailable", nil)
		} else {
			reply(403, "denied", "project_access_denied", nil)
		}
		return
	}
	if err = record("received"); err != nil {
		w.WriteHeader(503)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "audit_unavailable"})
		return
	}
	obj.Spec = manifest.Spec
	if obj.Annotations == nil {
		obj.Annotations = map[string]string{}
	}
	obj.Annotations["agents.paradise.dev/provenance-digest"] = evidence.ProvenanceDigest
	if create {
		options := &client.CreateOptions{}
		if dry {
			options.DryRun = []string{metav1.DryRunAll}
		}
		err = s.Client.Create(ctx, &obj, options)
	} else {
		options := &client.UpdateOptions{}
		if dry {
			options.DryRun = []string{metav1.DryRunAll}
		}
		err = s.Client.Update(ctx, &obj, options)
	}
	switch {
	case apierrors.IsConflict(err), apierrors.IsAlreadyExists(err), apierrors.IsNotFound(err):
		reply(409, "conflict", "agent_changed", nil)
	case apierrors.IsForbidden(err), apierrors.IsInvalid(err):
		reply(422, "denied", "admission_rejected", nil)
	case err != nil:
		reply(503, "unavailable", "storage_unavailable", nil)
	case dry:
		reply(200, "accepted", "validated", map[string]any{"provenanceDigest": evidence.ProvenanceDigest})
	default:
		target.UID, target.ResourceVersion = string(obj.UID), obj.ResourceVersion
		reply(200, "accepted", "applied", map[string]any{"uid": obj.UID, "resourceVersion": obj.ResourceVersion, "generation": obj.Generation, "provenanceDigest": evidence.ProvenanceDigest})
	}
}
