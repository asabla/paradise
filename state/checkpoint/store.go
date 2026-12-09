// Package checkpoint publishes and restores versioned project checkpoints.
package checkpoint

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
)

var (
	ErrConflict      = errors.New("checkpoint revision conflict")
	ErrRequestReused = errors.New("checkpoint request reused with different input")
	ErrIntegrity     = errors.New("checkpoint artifact integrity check failed")
)

type Store struct {
	db               *pgxpool.Pool
	objects          *minio.Client
	bucket           string
	maxArtifactBytes int64
}

// Open uses separately provisioned project credentials. The migration owner
// binds the database to the bucket; the invocation cannot choose its storage scope.
func Open(ctx context.Context, db *pgxpool.Pool, objects *minio.Client, project string, maxArtifactBytes int64) (*Store, error) {
	if db == nil || objects == nil || project == "" || maxArtifactBytes <= 0 {
		return nil, errors.New("project, scoped database and object clients, and an artifact size limit are required")
	}
	var actual, bucket string
	err := db.QueryRow(ctx, `SELECT p.name,a.bucket FROM paradise_state.project p CROSS JOIN paradise_state.artifact_store a
		WHERE p.singleton AND a.singleton AND p.schema_version=1 AND a.binding_version=1`).Scan(&actual, &bucket)
	if err != nil {
		return nil, fmt.Errorf("read project storage binding: %w", err)
	}
	if actual != project {
		return nil, errors.New("database belongs to another project")
	}
	return &Store{db, objects, bucket, maxArtifactBytes}, nil
}

type Write struct {
	Session          string
	Request          uuid.UUID
	ExpectedRevision int64
	Format           string
	FormatVersion    int32
	Payload          []byte
	Artifact         []byte // nil means absent; a non-nil empty slice is a zero-byte artifact.
}

type Snapshot struct {
	Revision      int64
	Request       uuid.UUID
	Format        string
	FormatVersion int32
	Payload       []byte
	Artifact      []byte
}

func (s *Store) Append(ctx context.Context, w Write) (int64, error) {
	if w.Request == uuid.Nil || w.Session == "" || w.ExpectedRevision < 0 || w.Format == "" || w.FormatVersion < 1 || w.Payload == nil || int64(len(w.Artifact)) > s.maxArtifactBytes {
		return 0, errors.New("invalid checkpoint input or artifact exceeds configured limit")
	}
	var digest *string
	var size *int64
	if w.Artifact != nil {
		sum := sha256.Sum256(w.Artifact)
		hash, n := hex.EncodeToString(sum[:]), int64(len(w.Artifact))
		digest, size = &hash, &n
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var revision int64
	err = tx.QueryRow(ctx, `SELECT paradise_state.append_checkpoint($1,$2,$3,$4,$5,$6,$7,$8)`,
		w.Session, w.Request, w.ExpectedRevision, w.Format, w.FormatVersion, w.Payload, digest, size).Scan(&revision)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch pg.Code {
			case "P5001":
				return 0, ErrConflict
			case "P5002":
				return 0, ErrRequestReused
			}
		}
		return 0, err
	}
	if digest != nil {
		opts := minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true}
		opts.SetMatchETagExcept("*")
		_, err = s.objects.PutObject(ctx, s.bucket, objectKey(*digest), bytes.NewReader(w.Artifact), *size, opts)
		if err != nil && minio.ToErrorResponse(err).Code != "PreconditionFailed" {
			return 0, err
		}
		if err = s.verify(ctx, *digest, *size, io.Discard); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return revision, nil
}

func objectKey(digest string) string { return "checkpoints/sha256/" + digest }

// Restore returns external bytes only after both their length and digest match.
func (s *Store) Restore(ctx context.Context, session string, revision int64) (Snapshot, error) {
	var snap Snapshot
	var digest *string
	var size *int64
	err := s.db.QueryRow(ctx, `SELECT revision,request_id,format,format_version,payload,artifact_sha256,artifact_bytes
		FROM paradise_state.checkpoints WHERE session_id=$1 AND revision=$2`, session, revision).
		Scan(&snap.Revision, &snap.Request, &snap.Format, &snap.FormatVersion, &snap.Payload, &digest, &size)
	if err != nil {
		return Snapshot{}, err
	}
	if digest != nil {
		var b bytes.Buffer
		if size == nil {
			return Snapshot{}, ErrIntegrity
		}
		if err = s.verify(ctx, *digest, *size, &b); err != nil {
			return Snapshot{}, err
		}
		snap.Artifact = append([]byte{}, b.Bytes()...)
	}
	return snap, nil
}

func (s *Store) verify(ctx context.Context, digest string, size int64, dst io.Writer) error {
	if size < 0 || size > s.maxArtifactBytes {
		return ErrIntegrity
	}
	object, err := s.objects.GetObject(ctx, s.bucket, objectKey(digest), minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer object.Close()
	hash := sha256.New()
	n, err := io.CopyN(io.MultiWriter(dst, hash), object, size)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	extra, err := io.CopyN(io.Discard, object, 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if n != size || extra != 0 || hex.EncodeToString(hash.Sum(nil)) != digest {
		return ErrIntegrity
	}
	return nil
}
