package project

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/projectdb"
	"github.com/google/uuid"
)

type CheckpointHistory struct {
	Project, Database string
	Policy            *Policy
}

type CheckpointRevision struct {
	ReleaseUID uuid.UUID
	Revision   int64
	RunUID     uuid.UUID
	RecordedAt *time.Time
	Recovery   string
}

func (r CheckpointRevision) PreviousRevision() int64 { return r.Revision - 1 }

type CheckpointPage struct {
	Items []CheckpointRevision
	Next  string
}

// History accepts an exact session and a position within its authorized
// records. The request never supplies an owner or a database selector.
func (s CheckpointHistory) History(parent context.Context, project string, session uuid.UUID, cursor string) (CheckpointPage, error) {
	out := CheckpointPage{Items: []CheckpointRevision{}}
	actor, ok := identity.Caller(parent)
	if !ok || project != s.Project {
		return out, ErrDenied
	}
	if _, err := s.Policy.Authorize(parent, project, Run); err != nil {
		return out, err
	}
	var afterRelease *uuid.UUID
	var afterRevision *int64
	if cursor != "" {
		release, raw, found := strings.Cut(cursor, ":")
		id, err := uuid.Parse(release)
		n, parseErr := strconv.ParseInt(raw, 10, 64)
		if !found || err != nil || id == uuid.Nil || id.String() != release || parseErr != nil || n < 1 || strconv.FormatInt(n, 10) != raw {
			return out, errInvalidPage
		}
		afterRelease, afterRevision = &id, &n
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	db, err := projectdb.Connect(ctx, s.Database)
	if err != nil {
		return out, err
	}
	defer db.Close(ctx)
	var actual string
	if err := db.QueryRow(ctx, "SELECT paradise_state.history_project()").Scan(&actual); err != nil || actual != project {
		return out, errors.New("expected the checkpoint history database for this project")
	}
	rows, err := db.Query(ctx, "SELECT * FROM paradise_state.runtime_history($1,$2,$3,$4)",
		projectdb.RuntimeHistoryOwnerKey(actor), session, afterRelease, afterRevision)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	const pageSize = 50
	for rows.Next() {
		var item CheckpointRevision
		if err = rows.Scan(&item.ReleaseUID, &item.Revision, &item.RunUID, &item.RecordedAt, &item.Recovery); err != nil {
			return CheckpointPage{}, err
		}
		if len(out.Items) == pageSize {
			last := out.Items[pageSize-1]
			out.Next = last.ReleaseUID.String() + ":" + strconv.FormatInt(last.Revision, 10)
			break
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return CheckpointPage{}, err
	}
	return out, nil
}
