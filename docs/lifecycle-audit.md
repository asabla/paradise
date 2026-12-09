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
