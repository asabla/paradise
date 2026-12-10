package project

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/fields"
)

type workspaceEntry struct {
	SessionID      string
	Desired, Phase string
	Generation     int64
}
type workspacePage struct {
	Items []workspaceEntry
	Next  string
}

// WorkspaceCatalog uses the same current Run grant and exact verified owner as
// the single-workspace read. The API server selects only that owner in the
// policy-mapped namespace; the response independently checks every record.
func (s Agents) WorkspaceCatalog(ctx context.Context, projectName, rawQuery string) (workspacePage, error) {
	ns, err := s.Policy.Authorize(ctx, projectName, Run)
	if err != nil {
		return workspacePage{}, err
	}
	actor, ok := identity.Caller(ctx)
	if !ok {
		return workspacePage{}, ErrDenied
	}
	owner := agents.WorkspaceOwner{Project: projectName, Issuer: actor.Issuer, Subject: actor.Subject}
	binding := sha256.Sum256([]byte(projectName + "\x00" + ns + "\x00" + actor.Issuer + "\x00" + actor.Subject))
	scope := "workspaces\x00" + hex.EncodeToString(binding[:]) + "\x00"
	opts, err := pageOptions(ns, scope, rawQuery)
	if err != nil {
		return workspacePage{}, err
	}
	opts.FieldSelector = fields.AndSelectors(
		fields.OneTermEqualSelector("spec.owner.project", projectName),
		fields.OneTermEqualSelector("spec.owner.issuer", actor.Issuer),
		fields.OneTermEqualSelector("spec.owner.subject", actor.Subject),
	)
	var list agents.AgentWorkspaceList
	if err = s.Reader.List(ctx, &list, &opts); err != nil {
		return workspacePage{}, err
	}
	page := workspacePage{Items: make([]workspaceEntry, 0, len(list.Items))}
	for i := range list.Items {
		w := &list.Items[i]
		id, err := uuid.Parse(w.Spec.Session)
		if w.Namespace != ns || w.Spec.Owner != owner || err != nil || id == uuid.Nil || id.String() != w.Spec.Session || w.Name != "ws-"+id.String() {
			continue
		}
		state := workspaceState(w)
		page.Items = append(page.Items, workspaceEntry{w.Spec.Session, state.Desired, state.Phase, state.Generation})
	}
	if list.Continue != "" {
		page.Next = base64.RawURLEncoding.EncodeToString([]byte(scope + list.Continue))
	}
	return page, nil
}
