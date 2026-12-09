# Project checkpoint storage

Provision one empty PostgreSQL database per project, owned by a migration
role. Give each project a distinct, unprivileged login for checkpoint
reads and writes. The migration owner and the writer must be different roles.
The migration removes public database access and grants the project writer
CONNECT and schema usage. Run it only on a dedicated, empty project database.

```sh
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -v project_name=weather \
  -v project_database=weather_state -v writer_role=weather_state_writer \
  -f config/state/v1.sql
```

The migration is transactional. The database records the project and schema
version. Migration ownership stays with the administrator. The writer can read
the state tables and call `paradise_state.append_checkpoint`. It cannot
directly insert, update or delete history.

A session starts at revision zero. An append supplies the session ID, a
request UUID, the expected revision, the adapter's format and format version,
opaque checkpoint bytes and an optional artifact SHA-256 and length. The
database locks the session, records the checkpoint and advances the revision
in one transaction. Two competing writes at the same revision have one
winner. SQLSTATE `P5001` identifies a revision conflict. An identical retry
returns its original revision even after subsequent writes. Reusing the
request UUID with different inputs returns `P5002`.

Restore a project archive into a fresh database. Provision the migration
owner, writer and restricted CONNECT grant on the target before restoring.
Verify project identity, both schema and adapter format versions, session
history and artifact bytes before routing reads to it. Keep the prior database
for rollback. A framework must pass its own restore conformance test before
advertising restart recovery. Production backup schedules and recovery
objectives are deployment decisions.

Run `./scripts/test-checkpoint-store` for two real project databases, conflicting
writes, retries, server restart and an independent restore of a known session.
