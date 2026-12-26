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

## What each adapter can recover

Use this table when deciding whether a replacement worker can take over a
session. The platform store restores the checkpoint format, version, bytes
and referenced artifacts for a project. The adapter interprets those bytes.
The runtime discovery field `restartRecovery` defaults to false.

| Adapter | Evidence after storage recovery | Evidence still needed for execution recovery |
| --- | --- | --- |
| LangGraph | The Python PostgreSQL saver restores the parent checkpoint, channel versions and pending writes for the same thread and checkpoint namespace. [Saver fixture](https://github.com/asabla/paradise/pull/100) | Replace the graph worker while interrupted and complete the original invocation. [#37](https://github.com/asabla/paradise/issues/37) |
| Eve | The PostgreSQL Workflow World restores the run, ordered events and outstanding wait. The restored store accepts the wait decision at the next event position. [World fixture](https://github.com/asabla/paradise/pull/101) | Resume the Eve worker and verify its original session across a deployment upgrade. [#30](https://github.com/asabla/paradise/issues/30) |
| Deep Agents | Its adapter has no independent restore evidence yet. | Recover the agent's graph state and any required workspace data together. [#37](https://github.com/asabla/paradise/issues/37) |
| Pydantic AI, Vercel AI SDK | No adapter-specific restore evidence yet. | Qualify each adapter's session and execution guarantees. [#35](https://github.com/asabla/paradise/issues/35) |
| Claude Agent SDK, OpenAI Agents SDK | No adapter-specific restore evidence yet. | Qualify each SDK's supported session lifecycle. [Claude](https://github.com/asabla/paradise/issues/36) · [OpenAI](https://github.com/asabla/paradise/issues/40) |
| Google ADK, Microsoft Agent Framework | No adapter-specific restore evidence yet. | Exercise each adapter with its supported state backend. [#41](https://github.com/asabla/paradise/issues/41) |
| CrewAI, LlamaIndex, custom OCI | Persistence depends on the packaged application. | Run conformance against the specific workload image and adapter version. [#39](https://github.com/asabla/paradise/issues/39) |

A recovery claim needs a test that replaces the worker, reopens the original
project and session using the supported storage and adapter versions, and
verifies the next observable result. Publish the claim for the tested profile
in [runtime discovery](runtime-protocol.md).

## Artifact publication and restore

Bind a dedicated S3 bucket to the project database as the migration owner.
Supply the adapter with a project writer login, a client restricted to that
bucket and an explicit maximum artifact size. Use TLS to connect to both
stores across a network.

```sh
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -v project_name=weather \
  -v project_database=weather_state -v writer_role=weather_state_writer \
  -v project_bucket=weather-artifacts -f config/state/artifacts-v1.sql
```

The Go package `state/checkpoint` checks the binding when opening the store.
Append validates the revision and request ID, conditionally creates the object
at `checkpoints/sha256/<digest>` and reads it back before committing the database
transaction. An interrupted write can leave an unreferenced object in the
bucket. A retry with the same input verifies and reuses the bytes. Restore
checks the length and digest before returning any artifact to the caller.
A missing object fails the restore. A zero-byte artifact is distinct from an
absent artifact.

For backup, take the database snapshot first, then copy every object referenced
by that snapshot while keeping source objects available. On a replacement S3
endpoint, provision the recorded bucket and its project grants, load the object
archive and restore the database into a fresh restricted database. Verify known
revisions through the adapter before directing traffic to the replacement.
The additive artifact binding leaves existing SQL checkpoint history readable.

Run `./scripts/test-artifact-store` for the PostgreSQL 19 and SeaweedFS 4.57
S3 integration. It exercises two projects, a failed publication, corrupted
bytes and recovery from independent object and database archives.

## LangGraph native checkpoints

LangGraph's Python saver owns its native tables in a separate `langgraph`
schema. It stores thread and namespace identifiers, parent checkpoints,
versioned channel values and pending task writes. This is separate from the
platform's optimistic revision API. Use a project database already provisioned
with `config/state/v1.sql`. Run the following as its migration owner, with
Python 3.15.2 and a private file containing the migration connection string.

```sh
python -m pip install --only-binary=:all: --require-hashes -r state/langgraph/requirements.txt
python state/langgraph/setup.py --project weather --writer weather_state_writer \
  --dsn-file /run/operator/weather-migration-dsn
```

Open the runtime's psycopg connection with the project writer, autocommit,
`row_factory=dict_row` and `options="-c search_path=langgraph"`. Pass it to
`PostgresSaver`. The migration login owns the native schema and migration
history. The runtime can insert and update checkpoint data. It has no schema
creation or history deletion grant. Use a serializer allowlist suitable for
the framework's data types. The conformance fixture uses primitives and bytes.

`./scripts/test-langgraph-store` exercises langgraph-checkpoint-postgres 3.2.1
using two projects with the same thread, checkpoint and task IDs. It verifies
both channel versions, parentage and pending writes after PostgreSQL restart
and after restoring an archive. Before upgrading the saver, take and validate
an archive of the project database. For rollback, restore that archive into a
fresh database using the original package lock and compare the native records
before routing sessions. This evidence covers checkpoint reads. Resuming live
graph execution is a separate adapter test.

[Configure and restore the native Workflow PostgreSQL store](workflow-storage.md).

[Run an encrypted project backup and recovery drill](project-backups.md).

## Owner-scoped session history

The Go host can record checkpoint history in the same project database and
transaction as the completed session result. Apply the history migration
as the migration owner and restart the updated durable session hosts.
Provision a dedicated login for the portal first.

```sh
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -v project_name=weather \
  -v project_database=weather_state -v writer_role=weather_state_writer \
  -v reader_role=weather_history_reader -f config/state/runtime-history-v1.sql
```

Configure the portal API with `--portal-checkpoint-project weather` and
`--portal-checkpoint-reader /run/project/checkpoint-history-dsn`. Under
**Sessions**, open the session ID. Project run access and the exact verified
owner are required. The portal login can call the metadata reader in that
project database. Checkpoint contents and artifact locations are outside
its grant.

Each row names the committed revision, release and run. A recovery row means
a continuation loaded the previous revision, committed its own result, and
ran in a different host instance from the author of the previous revision.
Cancelled or failed invocations have no committed checkpoint. Upgraded
hosts continue using existing storage keys. Existing revisions become
visible once the updated host successfully continues that session. Historical
commit times and host identity remain unknown for writes made before the
migration. Framework-native checkpoint stores have independent formats and
history. Include the metadata tables in the same database backup as the
checkpoints.
