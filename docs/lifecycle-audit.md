# Lifecycle audit storage

Provision a dedicated PostgreSQL database for the project API's lifecycle
audit. Run the schema migration as its owner. Supply an existing application
login with no inherited administrative privileges and a retention duration in
seconds chosen by the deployment operator.

```sh
psql "$MIGRATION_DATABASE" -v ON_ERROR_STOP=1 \
  -v writer_role="$AUDIT_WRITER_ROLE" -v retention_seconds="${AUDIT_RETENTION_SECONDS:?}" \
  -f config/audit/v1.sql
```

The migration is transactional. The API writer can append the verified issuer
and subject, project, operation, Agent, target UID and resource version,
request ID and result. PostgreSQL generates the timestamp. Credentials,
request bodies and Agent content have no audit columns. The writer cannot
read event rows, change past events, set timestamps or change retention.

Each new API database connection checks the writer's effective permissions and
the roles its login can assume. The API requires inserts on every audit input
column. It rejects ownership of the audit database or schema objects, event
read or rewrite privileges, caller-supplied event IDs or timestamps, and
authority to change retention. These checks run before startup pruning.
Use the restricted writer connection file for the API, including after a
database restore.

The schema owner controls `paradise_audit.retention`. The maintenance
function removes only events whose database timestamp is outside that window.
The store prunes on startup and provides a once-per-minute maintenance loop.
For deployments that must expire records while the API is offline, schedule
`SELECT paradise_audit.prune_expired()` under an authorized maintenance
identity. Backup retention is a separate operator setting.

Use a protected connection-string file and verified TLS for a remote
database. Unix sockets and loopback TCP support local testing. The store
requires an installed schema and explicit retention at startup.
`./scripts/test-lifecycle-audit` creates a disposable PostgreSQL server
and verifies migration rollback, concurrent appends, role permissions,
and expiration with known timestamps.

## Restore the audit database

Take an owner-controlled PostgreSQL archive of the `paradise_audit` schema.
Protect the archive as audit data. Provision the migration owner and
unprivileged writer role on a fresh PostgreSQL instance before running
`pg_restore --single-transaction --exit-on-error`. Preserve the archived
owners and grants. Reissue writer credentials through the operator's usual
credential store.

Before switching the API to the restored connection, compare the archived
event IDs, timestamps, request IDs and results with known records. Check the
retention setting and run `SELECT paradise_audit.prune_expired()` to account
for time spent offline. Verify the writer can append a new event and lacks
permission to read, rewrite or delete history or change retention.

`./scripts/test-lifecycle-audit --restore` exercises this procedure on two
independent PostgreSQL servers. The fixture compares every archived row and
checks the next generated event ID on the replacement server.

## Read one project's audit history

Install `config/audit/read-v1.sql` once as the audit migration owner. Give
the investigator a dedicated PostgreSQL login. Bind it to one project with
the following command, using an owner-controlled connection.

```sh
psql "$MIGRATION_DATABASE" -X -v ON_ERROR_STOP=1 \
  -v writer_role="$AUDIT_WRITER_ROLE" -v reader_role="$PROJECT_READER_ROLE" \
  -v project_name="$PROJECT" -f config/audit/grant-reader.sql
```

The login can select the retained rows in `paradise_audit.project_events`.
The view derives its project from the authenticated database login. Order by
`event_id` and use `WHERE event_id > ... ORDER BY event_id LIMIT ...` to page.
Expired events disappear from the view even between maintenance passes.

Revoke access by deleting the exact login's row from
`paradise_audit.read_grants` and revoking its SELECT privilege on the view.
Before dropping or reusing an investigator login, remove the binding. During
restore, provision dedicated roles under the intended identities before
restoring their grants or issuing new credentials. Check both an authorized
login and one whose binding was revoked.

### Kubernetes policy and credential access

Configure an administrator-owned API server audit sink for Metadata events. The sample `config/audit/kubernetes-policy.yaml` selects Secrets, ConfigMaps and namespaced RBAC. Merge these rules into the site's existing policy in the intended order. Preserve existing audit requirements and restrict access to log segments. The importer accepts the Kubernetes API server log as its identity source. Keep its file and namespace mapping outside tenant control.

Install `config/audit/kubernetes-v1.sql` after the workspace operations and reader migrations. Give the existing append-only writer the additional insert fields through the migration. Configure the source and import each closed, rotated segment.

```json
{"cluster":"cluster-a","namespaces":{"alpha-runtime":"alpha"},"policyNames":["project-policy","credential-grants"]}
```

```sh
paradise-audit-import --source /etc/paradise/audit-source.json \
  --audit-dsn-file /run/paradise/audit-writer /var/log/kubernetes/audit.log.1
```

The importer records the original authenticated user, the effective user for impersonation, project, operation, object identity, audit ID, outcome and event time. Watch initiation and completion are separate stages. It discards request URLs, headers, response text and object content and rejects body-bearing log records. Mapping and object selection happen before database insertion. Project readers get the same access and retention window as for lifecycle events. Replaying a rotated segment is idempotent, including after retention expiry. Monitor importer failures and retain source segments until ingestion succeeds. Local reads from an already-mounted file do not generate Kubernetes API events.
