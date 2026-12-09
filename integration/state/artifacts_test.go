//go:build integration

package state_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asabla/paradise/state/checkpoint"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const alphaBucket = "alpha-artifacts"
const betaBucket = "beta-artifacts"

var fixture = []byte{0, 255, 42, 0, 85}
var req = uuid.MustParse("324e2af6-17a0-4c28-a7d4-d327e90fc001")

func config(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("PARADISE_STATE_TEST_DIR"), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func client(t *testing.T, server, role string) *minio.Client {
	t.Helper()
	c, err := minio.New(config(t, server), &minio.Options{Creds: credentials.NewStaticV4(role, config(t, role), ""), Region: "us-east-1", MaxRetries: 1, BucketLookup: minio.BucketLookupPath})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func database(t *testing.T, name string) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(t.Context(), config(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}
func store(t *testing.T, db *pgxpool.Pool, c *minio.Client, name string) *checkpoint.Store {
	t.Helper()
	s, err := checkpoint.Open(t.Context(), db, c, name, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func bucket(t *testing.T, c *minio.Client, name string) {
	t.Helper()
	var err error
	for i := 0; i < 60; i++ {
		if err = c.MakeBucket(t.Context(), name, minio.MakeBucketOptions{}); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal(err)
}
func key() string {
	sum := sha256.Sum256(fixture)
	return "checkpoints/sha256/" + hex.EncodeToString(sum[:])
}

func TestPublish(t *testing.T) {
	admin := client(t, "source", "admin")
	bucket(t, admin, alphaBucket)
	bucket(t, admin, betaBucket)
	alphaDB, betaDB := database(t, "alpha-dsn"), database(t, "beta-dsn")
	alphaClient, betaClient := client(t, "source", "alpha"), client(t, "source", "beta")
	a, b := store(t, alphaDB, alphaClient, "alpha"), store(t, betaDB, betaClient, "beta")
	if _, err := checkpoint.Open(t.Context(), alphaDB, alphaClient, "beta", 4096); err == nil {
		t.Fatal("opened another project database")
	}
	w := checkpoint.Write{Session: "shared", Request: req, Format: "fixture", FormatVersion: 2, Payload: []byte{0, 13, 255}, Artifact: fixture}
	for i := 0; i < 2; i++ {
		if rev, err := a.Append(t.Context(), w); err != nil || rev != 1 {
			t.Fatalf("append %d: revision=%d err=%v", i, rev, err)
		}
	}
	betaWrite := w
	betaWrite.Artifact = []byte{19}
	if _, err := b.Append(t.Context(), betaWrite); err != nil {
		t.Fatal(err)
	}
	foreign := store(t, betaDB, alphaClient, "beta")
	betaWrite.ExpectedRevision = 1
	betaWrite.Request = uuid.New()
	if _, err := foreign.Append(t.Context(), betaWrite); err == nil {
		t.Fatal("cross-project object write succeeded")
	}
	var revision int64
	if err := betaDB.QueryRow(t.Context(), "SELECT revision FROM paradise_state.sessions WHERE session_id='shared'").Scan(&revision); err != nil || revision != 1 {
		t.Fatalf("failed artifact write published revision %d: %v", revision, err)
	}
	if _, err := foreign.Restore(t.Context(), "shared", 1); err == nil {
		t.Fatal("cross-project object read succeeded")
	}
	w.Artifact = []byte{9}
	if _, err := a.Append(t.Context(), w); !errors.Is(err, checkpoint.ErrRequestReused) {
		t.Fatalf("changed retry: %v", err)
	}
	w.Request = uuid.New()
	if _, err := a.Append(t.Context(), w); !errors.Is(err, checkpoint.ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	restored, err := a.Restore(t.Context(), "shared", 1)
	if err != nil || !bytes.Equal(restored.Artifact, fixture) || !bytes.Equal(restored.Payload, []byte{0, 13, 255}) {
		t.Fatalf("source restore: %v", err)
	}
	// Take the object archive independently, then prove a corrupt live object
	// cannot be published as restored application data.
	o, err := admin.GetObject(t.Context(), alphaBucket, key(), minio.GetObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(o)
	o.Close()
	if err != nil || !bytes.Equal(data, fixture) {
		t.Fatalf("archive data: %v", err)
	}
	if err = os.WriteFile(filepath.Join(os.Getenv("PARADISE_STATE_TEST_DIR"), "object.archive"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.PutObject(t.Context(), alphaBucket, key(), bytes.NewReader([]byte("bad!!")), 5, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if result, err := a.Restore(t.Context(), "shared", 1); !errors.Is(err, checkpoint.ErrIntegrity) || result.Artifact != nil {
		t.Fatalf("corrupt bytes returned: %v", err)
	}
}

func TestIndependentRestore(t *testing.T) {
	admin := client(t, "target", "admin")
	bucket(t, admin, alphaBucket)
	data := []byte(config(t, "object.archive"))
	if _, err := admin.PutObject(t.Context(), alphaBucket, key(), bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	s := store(t, database(t, "restore-dsn"), client(t, "target", "alpha"), "alpha")
	r, err := s.Restore(t.Context(), "shared", 1)
	if err != nil || r.Request != req || r.Revision != 1 || r.Format != "fixture" || r.FormatVersion != 2 || !bytes.Equal(r.Artifact, fixture) || !bytes.Equal(r.Payload, []byte{0, 13, 255}) {
		t.Fatalf("restored checkpoint is inconsistent: %+v %v", r, err)
	}
}

func TestEncryptedRestore(t *testing.T) {
	s := store(t, database(t, "dr-dsn"), client(t, "recovery", "alpha"), "alpha")
	r, err := s.Restore(t.Context(), "shared", 1)
	if err != nil || r.Request != req || r.Format != "fixture" || r.FormatVersion != 2 || !bytes.Equal(r.Artifact, fixture) || !bytes.Equal(r.Payload, []byte{0, 13, 255}) {
		t.Fatalf("recovered checkpoint does not match the source fixture: %v", err)
	}
	err = database(t, "dr-beta-dsn").Ping(t.Context())
	var denied *pgconn.PgError
	if !errors.As(err, &denied) || denied.Code != "42501" {
		t.Fatalf("expected PostgreSQL to deny the other project access: %v", err)
	}
}
