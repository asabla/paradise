package audit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/util/validation"
	strict "sigs.k8s.io/json"
)

// AuditSource maps namespaces from one operator-owned API server log. PolicyNames
// selects the ConfigMaps that carry a platform authorization or credential policy.
type AuditSource struct {
	Cluster     string            `json:"cluster"`
	Namespaces  map[string]string `json:"namespaces"`
	PolicyNames []string          `json:"policyNames"`
}

func ParseSource(r io.Reader) (AuditSource, error) {
	var s AuditSource
	b, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if err != nil || len(b) > 1<<20 {
		return s, errors.New("invalid source configuration")
	}
	issues, err := strict.UnmarshalStrict(b, &s)
	if err != nil || len(issues) != 0 || len(validation.IsDNS1123Subdomain(s.Cluster)) != 0 || len(s.Namespaces) == 0 {
		return s, errors.New("invalid audit source")
	}
	for ns, p := range s.Namespaces {
		if len(validation.IsDNS1123Label(ns)) != 0 || len(validation.IsDNS1123Label(p)) != 0 {
			return s, errors.New("invalid namespace to project mapping")
		}
	}
	for _, name := range s.PolicyNames {
		if len(validation.IsDNS1123Subdomain(name)) != 0 {
			return s, errors.New("invalid policy name")
		}
	}
	return s, nil
}

type kubeEvent struct {
	APIVersion, Kind, Level, AuditID, Stage, Verb string
	StageTimestamp                                time.Time
	User, ImpersonatedUser                        struct{ Username string }
	ObjectRef                                     struct{ Resource, Namespace, Name, UID, ResourceVersion, APIGroup, Subresource string }
	ResponseStatus                                struct{ Code int }
	RequestObject, ResponseObject                 json.RawMessage
}
type imported struct {
	event                   kubeEvent
	project, action, result string
}

func (s AuditSource) decode(data []byte) (*imported, error) {
	var e kubeEvent
	// Kubernetes metadata includes other fields such as URI, groups and annotations.
	// They may contain sensitive text. The importer never persists those fields.
	if err := json.Unmarshal(data, &e); err != nil || e.APIVersion != "audit.k8s.io/v1" || e.Kind != "Event" {
		return nil, errors.New("invalid Kubernetes audit event")
	}
	if e.Level != "Metadata" || len(e.RequestObject) > 0 || len(e.ResponseObject) > 0 {
		return nil, errors.New("metadata-only audit source required")
	}
	if e.Stage != "ResponseComplete" && !(e.Stage == "ResponseStarted" && e.Verb == "watch") {
		return nil, nil
	}
	ref := e.ObjectRef
	project, ok := s.Namespaces[ref.Namespace]
	if !ok || ref.Subresource != "" {
		return nil, nil
	}
	var kind string
	switch {
	case ref.APIGroup == "" && ref.Resource == "secrets":
		kind = "secret"
	case ref.APIGroup == "" && ref.Resource == "configmaps":
		for _, n := range s.PolicyNames {
			if n == ref.Name {
				kind = "policy"
				break
			}
		}
	case ref.APIGroup == "rbac.authorization.k8s.io" && ref.Resource == "roles":
		kind = "role"
	case ref.APIGroup == "rbac.authorization.k8s.io" && ref.Resource == "rolebindings":
		kind = "rolebinding"
	}
	if kind == "" {
		return nil, nil
	}
	switch e.Verb {
	case "get", "list", "watch", "create", "update", "patch", "delete", "deletecollection":
	default:
		return nil, nil
	}
	id, err := uuid.Parse(e.AuditID)
	if err != nil || id == uuid.Nil || id.String() != e.AuditID || e.StageTimestamp.IsZero() || e.User.Username == "" || len(e.User.Username) > 2048 || len(e.ImpersonatedUser.Username) > 2048 || e.ResponseStatus.Code < 100 || e.ResponseStatus.Code > 599 {
		return nil, errors.New("incomplete audit attribution")
	}
	result := "accepted"
	switch {
	case e.ResponseStatus.Code == 401 || e.ResponseStatus.Code == 403:
		result = "denied"
	case e.ResponseStatus.Code == 409:
		result = "conflict"
	case e.ResponseStatus.Code >= 500:
		result = "unavailable"
	case e.ResponseStatus.Code >= 400:
		result = "invalid"
	}
	return &imported{e, project, "kube." + kind + "." + e.Verb, result}, nil
}

// ImportKubernetes reads one API server NDJSON stream. Completed records commit
// independently; after an interruption the operator can safely replay the file.
func (s *Store) ImportKubernetes(ctx context.Context, source AuditSource, r io.Reader) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 8192), 1<<20)
	line := 0
	for scan.Scan() {
		line++
		if len(bytes.TrimSpace(scan.Bytes())) == 0 {
			continue
		}
		row, err := source.decode(scan.Bytes())
		if err != nil {
			return fmt.Errorf("audit event %d: %w", line, err)
		}
		if row == nil {
			continue
		}
		e := row.event
		target := e.ObjectRef.Resource
		if e.ObjectRef.Name != "" {
			target += "/" + e.ObjectRef.Name
		}
		effective := e.ImpersonatedUser.Username
		if effective == "" {
			effective = e.User.Username
		}
		_, err = s.pool.Exec(ctx, `INSERT INTO paradise_audit.lifecycle_events
    (issuer,subject,effective_subject,project,operation,agent,target_uid,resource_version,request_id,result,source_at,event_stage)
    SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::timestamptz,$12
    WHERE $11::timestamptz > statement_timestamp()-(SELECT seconds*interval '1 second' FROM paradise_audit.retention WHERE singleton)
    ON CONFLICT DO NOTHING`, "kubernetes://"+source.Cluster, e.User.Username, effective, row.project, row.action, target, e.ObjectRef.UID, e.ObjectRef.ResourceVersion, e.AuditID, row.result, e.StageTimestamp, e.Stage)
		if err != nil {
			return fmt.Errorf("could not commit audit event %d", line)
		}
	}
	return scan.Err()
}
