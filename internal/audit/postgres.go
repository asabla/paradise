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

func Open(ctx context.Context, dsnFile string) (*Store, error) {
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
		return nil, errors.New("audit schema or explicit retention setting unavailable")
	}
	if _, err := s.Prune(ctx); err != nil {
		pool.Close()
		return nil, errors.New("audit retention maintenance unavailable")
	}
	return s, nil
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
	principal, ok := identity.Caller(ctx)
	if !ok {
		return errors.New("verified identity required for lifecycle audit")
	}
	return s.append(ctx, principal, target, result)
}

func (s *Store) append(ctx context.Context, p identity.Principal, t Target, result string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO paradise_audit.lifecycle_events
		(issuer,subject,project,operation,agent,target_uid,resource_version,request_id,result)
		VALUES ($1,$2,$3,'agent.retire',$4,$5,$6,$7,$8)`,
		p.Issuer, p.Subject, t.Project, t.Agent, t.UID, t.ResourceVersion, t.RequestID, result)
	if err != nil {
		return errors.New("could not commit lifecycle audit event")
	}
	return nil
}
