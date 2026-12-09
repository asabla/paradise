package audit

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

type SummaryRow struct {
	At                           time.Time
	Operation, Result, RequestID string
}
type Summary struct {
	Retention int64
	Events    []SummaryRow
}

// SettingsSummary uses the separately provisioned project reader, never the writer.
func SettingsSummary(ctx context.Context, file, project string) (Summary, error) {
	var s Summary
	cfg, err := databaseConfig(file)
	if err != nil {
		return s, err
	}
	db, err := pgx.ConnectConfig(ctx, cfg.ConnConfig)
	if err != nil {
		return s, err
	}
	defer db.Close(ctx)
	err = db.QueryRow(ctx, "SELECT seconds FROM paradise_audit.project_retention WHERE project=$1", project).Scan(&s.Retention)
	if err != nil || s.Retention < 1 {
		return s, errors.New("project audit retention unavailable")
	}
	rows, err := db.Query(ctx, "SELECT recorded_at,operation,result,request_id::text FROM paradise_audit.project_events WHERE project=$1 ORDER BY event_id DESC LIMIT 30", project)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var r SummaryRow
		if err = rows.Scan(&r.At, &r.Operation, &r.Result, &r.RequestID); err != nil {
			return s, err
		}
		s.Events = append(s.Events, r)
	}
	return s, rows.Err()
}
