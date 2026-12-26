package runtimehost

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/asabla/paradise/internal/projectdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"k8s.io/apimachinery/pkg/util/validation"
)

type sessionDatabase struct {
	file, project, release string
	slots                  chan struct{}
	process                uuid.UUID
	recordHistory          bool
}
type sessionLease struct {
	store    *sessionDatabase
	conn     *pgx.Conn
	tx       pgx.Tx
	key      string
	revision int64
	ownerKey string
	session  uuid.UUID
}

const sessionFormat = "paradise.runtime.completed-result"

// ConfigureSessions is called before the host starts serving. A completed session
// belongs to its original issuer, subject, project and immutable release.
func (e *Engine) ConfigureSessions(ctx context.Context, file, project, release string) error {
	id, err := uuid.Parse(release)
	if file == "" || len(validation.IsDNS1123Label(project)) != 0 || err != nil || id == uuid.Nil || id.String() != release {
		return errors.New("configure the session writer, project and canonical release UID together")
	}
	db := &sessionDatabase{file: file, project: project, release: release, slots: make(chan struct{}, e.capacity), process: uuid.New()}
	conn, err := db.connect(ctx)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err = conn.QueryRow(ctx, `SELECT coalesce(has_function_privilege(current_user,
		to_regprocedure('paradise_state.append_runtime_checkpoint(text,uuid,bigint,bytea,text,uuid,uuid,uuid)'), 'EXECUTE'),false)`).Scan(&db.recordHistory); err != nil {
		return errors.New("could not check runtime history support")
	}
	e.sessions = db
	return nil
}
func (s *sessionDatabase) connect(ctx context.Context) (*pgx.Conn, error) {
	conn, err := projectdb.Connect(ctx, s.file)
	if err != nil {
		return nil, err
	}
	var eligible bool
	err = conn.QueryRow(ctx, `SELECT p.name=$1 AND p.schema_version=1 AND NOT EXISTS (
   SELECT FROM pg_roles r WHERE (r.rolname=session_user OR pg_has_role(session_user,r.oid,'SET') OR pg_has_role(session_user,r.oid,'USAGE'))
    AND (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolbypassrls OR r.rolreplication
         OR has_schema_privilege(r.oid,'paradise_state','CREATE')
         OR has_any_column_privilege(r.oid,'paradise_state.checkpoints','INSERT,UPDATE')
         OR has_table_privilege(r.oid,'paradise_state.checkpoints','DELETE,TRUNCATE')
         OR has_any_column_privilege(r.oid,'paradise_state.project','INSERT,UPDATE')))
   AND has_function_privilege(current_user,'paradise_state.append_checkpoint(text,uuid,bigint,text,integer,bytea,text,bigint)','EXECUTE')
   FROM paradise_state.project p WHERE singleton`, s.project).Scan(&eligible)
	if err != nil || !eligible {
		conn.Close(ctx)
		return nil, errors.New("expected the restricted checkpoint writer for this project")
	}
	return conn, nil
}
func (s *sessionDatabase) begin(parent context.Context, owner scope, session string, fresh bool) (*sessionLease, json.RawMessage, error) {
	id, err := uuid.Parse(session)
	if owner.project != s.project || err != nil || id == uuid.Nil || id.String() != session {
		return nil, nil, errMissing
	}
	select {
	case s.slots <- struct{}{}:
	default:
		return nil, nil, errFull
	}
	parts, _ := json.Marshal([]string{s.project, s.release, owner.principal.Issuer, owner.principal.Subject, session})
	lease := &sessionLease{store: s, key: fmt.Sprintf("runtime-v1:%x", sha256.Sum256(parts)), ownerKey: projectdb.RuntimeHistoryOwnerKey(owner.principal), session: id}
	keep := false
	defer func() {
		if !keep {
			lease.close()
		}
	}()
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	lease.conn, err = s.connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	lease.tx, err = lease.conn.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	var locked bool
	if err = lease.tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", lease.key).Scan(&locked); err != nil {
		return nil, nil, err
	}
	if !locked {
		return nil, nil, errBusy
	}
	var format string
	var version int
	var previous []byte
	err = lease.tx.QueryRow(ctx, `SELECT revision,format,format_version,CASE WHEN octet_length(payload)<=65536 AND artifact_sha256 IS NULL THEN payload END
    FROM paradise_state.checkpoints WHERE session_id=$1 ORDER BY revision DESC LIMIT 1`, lease.key).Scan(&lease.revision, &format, &version, &previous)
	if errors.Is(err, pgx.ErrNoRows) {
		if !fresh {
			return nil, nil, errMissing
		}
	} else if err != nil {
		return nil, nil, err
	} else if fresh || format != sessionFormat || version != 1 || !json.Valid(previous) {
		return nil, nil, errors.New("invalid session checkpoint")
	}
	keep = true
	return lease, previous, nil
}
func (l *sessionLease) save(parent context.Context, run string, result json.RawMessage) error {
	if len(result) > 65536 {
		return errors.New("session output exceeds checkpoint limit")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	var err error
	if l.store.recordHistory {
		_, err = l.tx.Exec(ctx, "SELECT paradise_state.append_runtime_checkpoint($1,$2,$3,$4,$5,$6,$7,$8)",
			l.key, run, l.revision, []byte(result), l.ownerKey, l.session, l.store.release, l.store.process)
	} else {
		_, err = l.tx.Exec(ctx, "SELECT paradise_state.append_checkpoint($1,$2,$3,$4,1,$5,NULL,NULL)", l.key, run, l.revision, sessionFormat, []byte(result))
	}
	if err != nil {
		return errors.New("session checkpoint failed")
	}
	return l.tx.Commit(ctx)
}
func (l *sessionLease) close() {
	if l.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = l.conn.Close(ctx)
		cancel()
	}
	<-l.store.slots
}
