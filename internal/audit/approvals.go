package audit

import (
	"context"
	"errors"

	"github.com/asabla/paradise/internal/identity"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"k8s.io/apimachinery/pkg/util/validation"
)

// ApprovalStore can call only the project-bound approval function as its dedicated login.
type ApprovalStore struct {
	pool    *pgxpool.Pool
	project string
}

func OpenApprovals(ctx context.Context, dsnFile, project string) (*ApprovalStore, error) {
	if len(validation.IsDNS1123Label(project)) != 0 {
		return nil, errors.New("invalid approval project")
	}
	cfg, err := databaseConfig(dsnFile)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		var restricted bool
		err := conn.QueryRow(ctx, `SELECT coalesce(paradise_audit.approval_project()=$1, false)
		    AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid)
		    AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
		    AND NOT has_schema_privilege(r.oid,'paradise_audit','CREATE')
		    AND NOT has_any_column_privilege(r.oid,'paradise_audit.lifecycle_events','SELECT,INSERT,UPDATE')
		    AND NOT has_table_privilege(r.oid,'paradise_audit.lifecycle_events','DELETE,TRUNCATE,TRIGGER')
		    AND NOT has_any_column_privilege(r.oid,'paradise_audit.project_events','SELECT')
		    AND NOT has_any_column_privilege(r.oid,'paradise_audit.approval_grants','SELECT,INSERT,UPDATE')
		    AND NOT has_table_privilege(r.oid,'paradise_audit.approval_grants','DELETE,TRUNCATE')
		    AND NOT has_function_privilege(r.oid,'paradise_audit.prune_expired()','EXECUTE')
		    AND has_function_privilege(r.oid,'paradise_audit.record_approval(text,text,text,uuid,uuid,uuid,text,text)','EXECUTE')
		    FROM pg_roles r WHERE rolname=session_user AND current_user=session_user`, project).Scan(&restricted)
		if err != nil || !restricted {
			return errors.New("project approval writer unavailable or incorrectly scoped")
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("unable to configure approval writer")
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("unable to connect as the project approval writer")
	}
	return &ApprovalStore{pool, project}, nil
}

func (s *ApprovalStore) Project() string { return s.project }

func (s *ApprovalStore) Close() { s.pool.Close() }

// An invalid client-supplied identifier has no place in the content-free log.
func canonicalUUID(raw string) *uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || id.String() != raw {
		return nil
	}
	return &id
}

func (s *ApprovalStore) Record(ctx context.Context, run, approval, request, operation, result string) error {
	p, ok := identity.Caller(ctx)
	if !ok {
		return errors.New("verified approval actor required")
	}
	_, err := s.pool.Exec(ctx, "SELECT paradise_audit.record_approval($1,$2,$3,$4,$5,$6,$7,$8)", s.project, p.Issuer, p.Subject, canonicalUUID(run), canonicalUUID(approval), request, operation, result)
	if err != nil {
		return errors.New("approval audit unavailable")
	}
	return nil
}
