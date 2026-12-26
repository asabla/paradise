package project

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/releaseworker"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	strict "sigs.k8s.io/json"
)

type Rollbacks struct {
	Project, Database string
	Policy            *Policy
	Reader            client.Client
	Audit             *audit.Store
	Trust             admission.Trust
	Promotion         bool
	Origin            string
}
type RollbackRequest struct {
	AgentUID   string `json:"agentUID"`
	ReleaseUID string `json:"releaseUID"`
	WorkerUID  string `json:"workerUID"`
	Decision   string `json:"decision"`
	Revision   *int64 `json:"revision"`
}

func (s Rollbacks) Register(mux *http.ServeMux) {
	path := "/v1/projects/{project}/agents/{agent}/rollback"
	if s.Promotion {
		path = "/v1/projects/{project}/agents/{agent}/promotion"
		mux.Handle("GET "+path+"/comparisons/{decision}", s)
	}
	mux.Handle("GET "+path, s)
	mux.Handle("POST "+path, s)
}

func (s Rollbacks) target(ctx context.Context, obj *agents.Agent, id string) (releaseworker.Target, error) {
	list := client.ListOptions{Namespace: obj.Namespace, Limit: 100, FieldSelector: fields.OneTermEqualSelector("spec.agentUID", string(obj.UID))}
	for {
		var page agents.AgentReleaseList
		if err := s.Reader.List(ctx, &page, &list); err != nil {
			return releaseworker.Target{}, err
		}
		for _, r := range page.Items {
			if string(r.UID) == id && r.Spec.AgentUID == obj.UID && r.Spec.Agent == obj.Name {
				return releaseworker.Target{Client: s.Reader, Namespace: obj.Namespace, Release: r.Name, ReleaseUID: r.UID}, nil
			}
		}
		if page.Continue == "" {
			return releaseworker.Target{}, apierrors.NewNotFound(agents.GroupVersion.WithResource("agentreleases").GroupResource(), id)
		}
		list.Continue = page.Continue
	}
}
func (s Rollbacks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	p, name := r.PathValue("project"), r.PathValue("agent")
	mutation := r.Method == http.MethodPost
	operation, auditOperation := Rollback, "agent.rollback"
	if s.Promotion {
		operation, auditOperation = ReviewRelease, "agent.promote"
	}
	target := audit.Target{Project: s.Project, Agent: auditName(name), RequestID: uuid.NewString()}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-ID", target.RequestID)
	record := func(result string) error {
		end, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer done()
		return s.Audit.RecordAction(end, auditOperation, target, result)
	}
	reply := func(status int, result string, body any) {
		if mutation && record(result) != nil {
			status = http.StatusServiceUnavailable
			result = "audit_unavailable"
			body = nil
		}
		if body == nil {
			body = map[string]string{"code": result}
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	actor, ok := identity.Caller(ctx)
	ns, err := s.Policy.Authorize(ctx, p, operation)
	if !ok || p != s.Project || errors.Is(err, ErrDenied) {
		reply(403, "denied", nil)
		return
	}
	if err != nil {
		reply(503, "unavailable", nil)
		return
	}
	if s.Promotion && mutation && (s.Origin == "" || r.Header.Get("Origin") != s.Origin || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
		reply(403, "denied", nil)
		return
	}
	if len(validation.IsDNS1123Label(name)) != 0 || r.URL.RawQuery != "" {
		reply(400, "invalid", nil)
		return
	}
	var a agents.Agent
	if err = s.Reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &a); err != nil {
		if apierrors.IsNotFound(err) {
			reply(404, "denied", nil)
		} else {
			reply(503, "unavailable", nil)
		}
		return
	}
	if !a.DeletionTimestamp.IsZero() || a.Labels["agents.paradise.dev/release-uid"] != "" {
		reply(409, "conflict", nil)
		return
	}
	target.UID = string(a.UID)
	db, err := routing.Open(ctx, s.Database, p)
	if err != nil {
		reply(503, "unavailable", nil)
		return
	}
	defer db.Close(ctx)
	if !mutation {
		var data json.RawMessage
		if decision := r.PathValue("decision"); s.Promotion && decision != "" {
			id, parseErr := uuid.Parse(decision)
			if parseErr != nil || id == uuid.Nil || id.String() != decision {
				reply(400, "invalid", nil)
				return
			}
			data, err = db.GateComparison(ctx, string(a.UID), decision)
		} else if s.Promotion {
			data, err = db.PromotionOptions(ctx, string(a.UID))
		} else {
			data, err = db.RollbackOptions(ctx, string(a.UID))
		}
		if err != nil {
			reply(503, "unavailable", nil)
			return
		}
		reply(200, "read", data)
		return
	}
	var request RollbackRequest
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil || kind != "application/json" {
		reply(400, "invalid", nil)
		return
	}
	bad, err := strict.UnmarshalStrict(raw, &request)
	if err != nil || len(bad) > 0 || request.Revision == nil || *request.Revision < 0 || (!s.Promotion && *request.Revision < 1) {
		reply(400, "invalid", nil)
		return
	}
	for _, id := range []string{request.AgentUID, request.WorkerUID, request.ReleaseUID, request.Decision} {
		u, err := uuid.Parse(id)
		if err != nil || u == uuid.Nil || u.String() != id {
			reply(400, "invalid", nil)
			return
		}
	}
	target.ResourceVersion = strconv.FormatInt(*request.Revision, 10)
	if request.AgentUID != string(a.UID) {
		reply(409, "conflict", nil)
		return
	}
	release, err := s.target(ctx, &a, request.ReleaseUID)
	if err != nil {
		if apierrors.IsNotFound(err) {
			reply(409, "conflict", nil)
		} else {
			reply(503, "unavailable", nil)
		}
		return
	}
	worker, err := release.Ready(ctx, types.UID(request.WorkerUID))
	if err != nil || worker.ProtocolVersion != runtimev1.ProtocolVersion {
		reply(409, "conflict", nil)
		return
	}
	if _, err = s.Trust.Evidence(ctx, worker.Image, worker.ProvenanceDigest); err != nil {
		reply(422, "invalid", map[string]string{"code": "unverified_artifact"})
		return
	}
	if err = record("received"); err != nil {
		w.WriteHeader(503)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "audit_unavailable"})
		return
	}
	live, err := release.Ready(ctx, worker.WorkerUID)
	if err != nil || live != worker {
		reply(409, "conflict", nil)
		return
	}
	if nowNS, err := s.Policy.Authorize(ctx, p, operation); err != nil || nowNS != ns || !identity.ValidUntil(ctx).After(time.Now()) {
		reply(403, "denied", nil)
		return
	}
	var applied int64
	if s.Promotion {
		applied, err = db.PromoteCandidate(ctx, request.AgentUID, request.ReleaseUID, request.WorkerUID, *request.Revision, worker.Image, worker.ProvenanceDigest, request.Decision, actor)
	} else {
		applied, err = db.Rollback(ctx, request.AgentUID, request.ReleaseUID, request.WorkerUID, *request.Revision, worker.Image, worker.ProvenanceDigest, request.Decision, actor)
	}
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "P0001" || pg.Code == "P0002") {
			reply(409, "conflict", nil)
		} else {
			reply(503, "unavailable", nil)
		}
		return
	}
	reply(200, "accepted", map[string]any{"releaseUID": request.ReleaseUID, "revision": applied})
}
