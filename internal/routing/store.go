// Package routing binds release operations to the configured project database.
package routing

import (
	"context"
	"errors"
	"github.com/asabla/paradise/internal/projectdb"

	"github.com/jackc/pgx/v5"
)

type Store struct{ conn *pgx.Conn }

func Open(ctx context.Context, file, project string) (*Store, error) {
	c, err := projectdb.Connect(ctx, file)
	if err != nil {
		return nil, err
	}
	var name string
	if err = c.QueryRow(ctx, "SELECT paradise_routing.project_name()").Scan(&name); err != nil || name != project {
		c.Close(ctx)
		return nil, errors.New("routing database belongs to another project or is not configured")
	}
	return &Store{c}, nil
}

func (s *Store) Close(ctx context.Context) { _ = s.conn.Close(ctx) }
func (s *Store) Stage(ctx context.Context, a, r, w string) error {
	_, err := s.conn.Exec(ctx, "SELECT paradise_routing.stage($1,$2,$3)", a, r, w)
	return err
}
func (s *Store) Promote(ctx context.Context, a, r, w string, revision int64) (int64, error) {
	var next int64
	err := s.conn.QueryRow(ctx, "SELECT paradise_routing.promote($1,$2,$3,$4)", a, r, w, revision).Scan(&next)
	return next, err
}
func (s *Store) Bind(ctx context.Context, a, session string) (release, worker string, err error) {
	err = s.conn.QueryRow(ctx, "SELECT release_uid::text,worker_uid::text FROM paradise_routing.bind_session($1,$2)", a, session).Scan(&release, &worker)
	return
}
func (s *Store) Pin(ctx context.Context, a, session, release, pod, instance string) (string, string, error) {
	var uid, id string
	err := s.conn.QueryRow(ctx, "SELECT pinned_pod::text,pinned_container FROM paradise_routing.pin_instance($1,$2,$3,$4,$5)", a, session, release, pod, instance).Scan(&uid, &id)
	return uid, id, err
}
func (s *Store) Finish(ctx context.Context, a, session, release string) error {
	_, err := s.conn.Exec(ctx, "SELECT paradise_routing.finish_session($1,$2,$3)", a, session, release)
	return err
}
func (s *Store) Retire(ctx context.Context, a, release, worker string) error {
	_, err := s.conn.Exec(ctx, "SELECT paradise_routing.retire($1,$2,$3)", a, release, worker)
	return err
}
