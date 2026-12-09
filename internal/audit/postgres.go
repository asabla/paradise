// Package audit writes the minimal lifecycle record to an operator-owned database.
package audit

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Target contains only the identifiers needed to correlate an authorized
// lifecycle action. Request bodies, authorization headers and tokens have no field.
type Target struct {
	Project, Agent, UID, ResourceVersion, RequestID string
}

type Store struct {
	pool *pgxpool.Pool
}

func databaseConfig(dsnFile string) (*pgxpool.Config, error) {
	data, err := os.ReadFile(dsnFile)
	if err != nil {
		return nil, errors.New("cannot read lifecycle audit database configuration")
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil, errors.New("empty lifecycle audit database configuration")
	}
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, errors.New("invalid lifecycle audit database configuration")
	}
	c := cfg.ConnConfig
	if !secureHost(c.Host, c.TLSConfig) {
		return nil, errors.New("remote lifecycle audit databases require verified TLS")
	}
	for _, fallback := range c.Fallbacks {
		if !secureHost(fallback.Host, fallback.TLSConfig) {
			return nil, errors.New("remote audit fallback databases require verified TLS")
		}
	}
	return cfg, nil
}

func Open(ctx context.Context, dsnFile string) (*Store, error) {
	cfg, err := databaseConfig(dsnFile)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = verifyWriter
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("cannot open lifecycle audit database")
	}
	s := &Store{pool: pool}
	// The migration owner explicitly configures retention. Starting also prunes
	// events that expired while this API replica was offline.
	var seconds int64
	if err := pool.QueryRow(ctx, "SELECT seconds FROM paradise_audit.retention WHERE singleton").Scan(&seconds); err != nil || seconds < 1 {
		pool.Close()
		if errors.Is(err, errAuditPrivileges) {
			return nil, errAuditPrivileges
		}
		return nil, errors.New("audit schema or explicit retention setting unavailable")
	}
	if _, err := s.Prune(ctx); err != nil {
		pool.Close()
		return nil, errors.New("audit retention maintenance unavailable")
	}
	return s, nil
}

var errAuditPrivileges = errors.New("lifecycle audit connection requires the restricted append-only writer")

// Check effective privileges and roles the login can assume before admitting a
// connection to the pool. In particular, Open must not prune as a migration owner.
func verifyWriter(ctx context.Context, conn *pgx.Conn) error {
	const query = `
WITH owners AS (
    SELECT datdba AS oid FROM pg_database WHERE datname=current_database()
    UNION SELECT nspowner FROM pg_namespace WHERE nspname='paradise_audit'
    UNION SELECT relowner FROM pg_class WHERE relnamespace='paradise_audit'::regnamespace
    UNION SELECT proowner FROM pg_proc WHERE oid='paradise_audit.prune_expired()'::regprocedure
), usable AS (
    SELECT * FROM pg_roles WHERE rolname=current_user
        OR pg_has_role(session_user, oid, 'SET') OR pg_has_role(session_user, oid, 'USAGE')
)
SELECT NOT EXISTS (
    SELECT FROM usable r
    WHERE r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.oid IN (SELECT oid FROM owners)
       OR has_schema_privilege(r.oid,'paradise_audit','CREATE')
       OR has_any_column_privilege(r.oid,'paradise_audit.lifecycle_events','SELECT,UPDATE')
       OR has_any_column_privilege(r.oid,to_regclass('paradise_audit.project_events'),'SELECT')
       OR has_any_column_privilege(r.oid,to_regclass('paradise_audit.read_grants'),'INSERT,UPDATE')
       OR has_table_privilege(r.oid,to_regclass('paradise_audit.read_grants'),'DELETE,TRUNCATE')
       OR has_column_privilege(r.oid,'paradise_audit.lifecycle_events','event_id','INSERT')
       OR has_column_privilege(r.oid,'paradise_audit.lifecycle_events','recorded_at','INSERT')
       OR has_table_privilege(r.oid,'paradise_audit.lifecycle_events','DELETE,TRUNCATE,TRIGGER')
       OR has_any_column_privilege(r.oid,'paradise_audit.retention','INSERT,UPDATE')
       OR has_table_privilege(r.oid,'paradise_audit.retention','DELETE,TRUNCATE,TRIGGER')
) AND NOT EXISTS (
    SELECT FROM unnest(ARRAY['issuer','subject','project','operation','agent','target_uid',
                             'resource_version','request_id','result']) AS required(col)
    WHERE NOT has_column_privilege(current_user,'paradise_audit.lifecycle_events',col,'INSERT')
)`
	var eligible bool
	if err := conn.QueryRow(ctx, query).Scan(&eligible); err != nil {
		return errors.New("could not verify lifecycle audit writer privileges")
	}
	if !eligible {
		return errAuditPrivileges
	}
	return nil
}

func secureHost(host string, cfg *tls.Config) bool {
	return strings.HasPrefix(host, "/") || host == "localhost" || net.ParseIP(host).IsLoopback() ||
		(cfg != nil && !cfg.InsecureSkipVerify)
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Prune(ctx context.Context) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, "SELECT paradise_audit.prune_expired()").Scan(&count)
	return count, err
}

func (s *Store) Maintain(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.Prune(ctx); err != nil && ctx.Err() == nil {
				report(errors.New("audit retention maintenance failed"))
			}
		}
	}
}

// Record takes identity only from the verified request context.
func (s *Store) Record(ctx context.Context, target Target, result string) error {
	return s.RecordAction(ctx, "agent.retire", target, result)
}

// RecordAction records a fixed platform operation against the verified caller.
func (s *Store) RecordAction(ctx context.Context, operation string, target Target, result string) error {
	principal, ok := identity.Caller(ctx)
	if !ok {
		return errors.New("verified identity required for lifecycle audit")
	}
	return s.appendAction(ctx, principal, operation, target, result)
}
func (s *Store) appendAction(ctx context.Context, p identity.Principal, operation string, t Target, result string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO paradise_audit.lifecycle_events
		(issuer,subject,project,operation,agent,target_uid,resource_version,request_id,result)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, p.Issuer, p.Subject, t.Project, operation, t.Agent, t.UID, t.ResourceVersion, t.RequestID, result)
	if err != nil {
		return errors.New("could not commit lifecycle audit event")
	}
	return nil
}
