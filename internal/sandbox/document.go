package sandbox

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Documents struct {
	Native            Native
	Reader            client.Reader
	Policy            *project.Policy
	Project, Database string
}
type DocumentResult struct {
	TraceID     string                `json:"-"`
	Digest      string                `json:"digest"`
	Observation telemetry.Observation `json:"observation"`
}

var documentHash = regexp.MustCompile("^sha256:[0-9a-f]{64}$")
var ErrWorkspaceUnavailable = errors.New("workspace unavailable")
var ErrDocumentMissing = errors.New("document workspace unavailable to caller")

func (s Documents) current(ctx context.Context, session string) (*agents.AgentWorkspace, error) {
	ns, err := s.Policy.Authorize(ctx, s.Project, project.Run)
	if err != nil {
		return nil, err
	}
	caller, _ := identity.Caller(ctx)
	var binding core.Namespace
	if err = s.Reader.Get(ctx, client.ObjectKey{Name: s.Native.Workspace}, &binding); err != nil {
		return nil, err
	}
	if binding.Labels["agents.paradise.dev/openshell-project"] != s.Project || binding.DeletionTimestamp != nil {
		return nil, ErrWorkspaceUnavailable
	}
	var w agents.AgentWorkspace
	if err = s.Reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: "ws-" + session}, &w); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, ErrDocumentMissing
		}
		return nil, err
	}
	if w.Spec.Owner != (agents.WorkspaceOwner{Project: s.Project, Issuer: caller.Issuer, Subject: caller.Subject}) || w.Spec.Session != session {
		return nil, ErrDocumentMissing
	}
	if w.UID == "" || w.Status.NativeID == "" || w.DeletionTimestamp != nil || w.Spec.Desired != "Running" || w.Status.Phase != "Running" || w.Generation != w.Status.ObservedGeneration {
		return nil, ErrWorkspaceUnavailable
	}
	native, err := s.Native.lookup(ctx, string(w.UID))
	if err != nil {
		return nil, err
	}
	if native == nil || native.ID != w.Status.NativeID || !strings.EqualFold(native.Phase, "ready") {
		return nil, ErrWorkspaceUnavailable
	}
	return &w, nil
}

func (s Documents) Measure(ctx context.Context, run, expectedSession, expectedWorkspace string) (DocumentResult, error) {
	var result DocumentResult
	if _, err := s.Policy.Authorize(ctx, s.Project, project.Run); err != nil {
		return result, err
	}
	caller, _ := identity.Caller(ctx)
	b, err := routing.TraceBinding(ctx, s.Database, s.Project, run, caller)
	if err != nil {
		return result, err
	}
	if expectedSession != "" && b.SessionID != expectedSession {
		return result, ErrDocumentMissing
	}
	w, err := s.current(ctx, b.SessionID)
	if err != nil {
		return result, err
	}
	if expectedWorkspace != "" && string(w.UID) != expectedWorkspace {
		return result, ErrDocumentMissing
	}
	start := time.Now()
	raw, err := s.Native.call(ctx, "exec", "--no-tty", "--no-login-shell", "--timeout", "10", name(string(w.UID)), "--", "/usr/local/bin/paradise-document")
	end := start.UnixNano() + time.Since(start).Nanoseconds()
	if err != nil {
		return result, err
	}
	sum := strings.TrimSuffix(string(raw), "\n")
	if !documentHash.MatchString(sum) {
		return result, ErrWorkspaceUnavailable
	}
	current, err := s.current(ctx, b.SessionID)
	if err != nil {
		return result, err
	}
	if current.UID != w.UID || current.ResourceVersion != w.ResourceVersion {
		return result, ErrWorkspaceUnavailable
	}
	result.TraceID = b.TraceID
	result.Digest = sum
	result.Observation = telemetry.Observation{Operation: "execute_tool", Start: strconv.FormatInt(start.UnixNano(), 10), End: strconv.FormatInt(end, 10),
		Claims: map[string]string{"paradise.project.name": b.Project, "paradise.run.id": run, "paradise.session.id": b.SessionID}}
	return result, nil
}
