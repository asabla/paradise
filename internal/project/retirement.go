package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	strictjson "sigs.k8s.io/json"
)

type Retirements struct {
	Policy *Policy
	Client client.Client
	Audit  *audit.Store
}

type receiptResponse struct {
	Code      string `json:"code"`
	Operation string `json:"operation,omitempty"`
}

func auditName(name string) string {
	if len(validation.IsDNS1123Label(name)) != 0 {
		return "(invalid)"
	}
	return name
}

func (s Retirements) Register(mux *http.ServeMux) {
	mux.Handle("POST /v1/projects/{project}/agents/{agent}/retirements", s)
}

func (s Retirements) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	project, name := r.PathValue("project"), r.PathValue("agent")
	keys := r.Header.Values("Idempotency-Key")
	requestID := uuid.NewString()
	keyValid := false
	if len(keys) == 1 {
		id, err := uuid.Parse(keys[0])
		if err == nil && id != uuid.Nil && keys[0] == id.String() {
			requestID, keyValid = id.String(), true
		}
	}
	target := audit.Target{Project: auditName(project), Agent: auditName(name), RequestID: requestID}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-ID", requestID)
	reply := func(status int, result, code, operation string) {
		// Finish the audit attempt even if the caller disconnected after admission.
		finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.Audit.Record(finish, target, result); err != nil {
			status, code, operation = 503, "audit_unavailable", ""
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(receiptResponse{code, operation})
	}
	ns, err := s.Policy.Authorize(ctx, project, Delete)
	if errors.Is(err, ErrDenied) {
		reply(403, "denied", "project_access_denied", "")
		return
	}
	if err != nil {
		reply(503, "unavailable", "service_unavailable", "")
		return
	}
	if !keyValid || target.Agent != name {
		reply(400, "invalid", "invalid_request", "")
		return
	}
	var pre struct {
		UID             types.UID `json:"uid"`
		ResourceVersion string    `json:"resourceVersion"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		reply(400, "invalid", "invalid_request", "")
		return
	}
	problems, err := strictjson.UnmarshalStrict(data, &pre)
	if err != nil || len(problems) != 0 || pre.UID == "" || pre.ResourceVersion == "" {
		reply(400, "invalid", "invalid_request", "")
		return
	}
	caller, _ := identity.Caller(ctx) // Authorize checked the verified principal.
	scope, _ := json.Marshal([]string{caller.Issuer, caller.Subject, project, ns, requestID})
	hash := sha256.Sum256(scope)
	key := client.ObjectKey{Namespace: ns, Name: "retire-" + hex.EncodeToString(hash[:24])}
	spec := agents.RetirementSpec{Agent: name, UID: pre.UID, ResourceVersion: pre.ResourceVersion}
	var receipt agents.AgentRetirement
	err = s.Client.Get(ctx, key, &receipt)
	if apierrors.IsNotFound(err) {
		var current agents.Agent
		err = s.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &current)
		if apierrors.IsNotFound(err) || (err == nil && (current.UID != pre.UID || current.ResourceVersion != pre.ResourceVersion)) {
			// A co-submitter may have already enqueued and retired this revision.
			err = s.Client.Get(ctx, key, &receipt)
			if apierrors.IsNotFound(err) {
				reply(409, "conflict", "precondition_failed", "")
				return
			}
		} else if err == nil {
			target.UID, target.ResourceVersion = string(current.UID), current.ResourceVersion
			if err := s.Audit.Record(ctx, target, "received"); err != nil {
				w.WriteHeader(503)
				_ = json.NewEncoder(w).Encode(receiptResponse{Code: "audit_unavailable"})
				return
			}
			receipt = agents.AgentRetirement{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: ns}, Spec: spec}
			err = s.Client.Create(ctx, &receipt)
			if apierrors.IsAlreadyExists(err) {
				err = s.Client.Get(ctx, key, &receipt)
			}
		}
	}
	if err != nil {
		reply(503, "unavailable", "service_unavailable", "")
		return
	}
	if receipt.Spec != spec {
		reply(409, "conflict", "idempotency_key_reused", "")
		return
	}
	target.UID, target.ResourceVersion = string(receipt.Spec.UID), receipt.Spec.ResourceVersion
	switch receipt.Status.Phase {
	case "Complete":
		reply(200, "complete", "retirement_complete", key.Name)
	case "Rejected":
		reply(409, "conflict", "retirement_rejected", key.Name)
	case "", "Prepared":
		reply(202, "accepted", "retirement_pending", key.Name)
	default:
		reply(503, "unavailable", "service_unavailable", "")
	}
}
