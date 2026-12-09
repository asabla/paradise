# Native workflow storage

Eve 1.10.0 documents the self-hosted PostgreSQL World as a Workflow backend.
Paradise pins `@workflow/world-postgres` 5.6.1 for storage conformance. Its
schema tracks workflow deployment, run ID, event order and outstanding waits.
A project receives its own physical database, migration owner and data writer.

In the project database prepared with `config/state/v1.sql`, install the native
package from the lockfile. Run upstream migrations with the migration owner's
connection string supplied privately to the bootstrap process. Apply the data
grants using the same owner.

```sh
npm --prefix state/workflow ci --ignore-scripts
WORKFLOW_POSTGRES_URL="$MIGRATION_DSN" state/workflow/node_modules/.bin/bootstrap
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -v project_name=weather \
  -v writer_role=weather_state_writer -f state/workflow/grants.sql
```

The writer can record and read run, event and wait data. Upstream migrations,
queue infrastructure, worker execution and HTTP routes have separate privilege
requirements. The storage test runs the World in process and starts no queue,
inference service or HTTP listener.

Back up the complete project database and preserve role ownership and grants
during restore. Install the same package version when opening a restored run.
`./scripts/test-workflow-store` writes the same run ID to two projects, restores
one into a fresh database and delivers the saved wait decision at the next
event position using the restored writer sequence. It checks the source and
the other project still have their original events. After an incompatible
migration, restore the pre-upgrade archive and use the prior dependency lock.
An Eve adapter needs separate evidence for end-to-end execution recovery.

[Upstream Workflow PostgreSQL package](https://www.npmjs.com/package/@workflow/world-postgres/v/5.6.1)
