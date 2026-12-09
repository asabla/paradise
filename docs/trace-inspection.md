# Inspect a project's traces

The inspection listener returns a run's observed intervals to its verified owner while that person or service account still has run access in the project. The response identifies the Agent, immutable release, session, run, trace and root span. A page may be empty, partially sampled, or contain a failed operation's interval. Use the runtime status endpoint to determine whether a run completed.

Install `config/telemetry/inspection-v1.sql` after the project trace migrations. Supply the existing project, database, writer, router and ingress role variables plus a dedicated unprivileged login as `reader_role`. Use distinct reader and reporter connection files. Configure the policy as the database migration owner. For example, this test policy retains observation rows for an hour, access history for a day, and accepts up to ten new spans per project per minute.

```sql
INSERT INTO paradise_trace.inspection_policy(span_seconds,audit_seconds,spans_per_minute)
VALUES (3600,86400,10);
```

Enable `--inspect` on the authenticated reporter ingress. Each observation then requires a canonical UUID in `Idempotency-Key`. Retry the same source, run and interval with the same key. The runtime has one root interval. Each child has a deterministic span ID per key. The database serializes budget use across all ingress replicas. HTTP 204 means that the policy sampled out the interval. A retained interval is committed before export. If the Collector is unavailable, retry the same observation after HTTP 503. The stored interval records the reporter observation independently of downstream export availability.

By default the inspection store captures no content categories. An owner can set `capture_labels` to a finite array of reviewed, nonsecret application labels such as `ARRAY['neutral']`. A reporter can send an optional object such as `"capture":{"category":"neutral"}`. Ingress selects only an exact configured category and drops every other field before recording or exporting the observation. Tokens, prompts and free-form text have no storage field. Category values stay out of OTLP. Removing a category immediately hides previous occurrences from readers. Keep credentials and user identifiers out of the operator's vocabulary.

Start a second `paradise-trace-ingress` process with `--read-only --project weather --database /run/secrets/weather-trace-reader`, plus its TLS key pair, issuer, audience and project policy. The reporter process requires the authorized mTLS certificate and an owner token. The reader uses the caller's OIDC token over TLS and its own database login. Keep PostgreSQL, raw OTLP receivers and storage backends private.

`GET /v1/projects/weather/runs/{run}/trace` returns at most 100 observations ordered by span ID. Continue with `?after=<last-span-id>`. Reread from the beginning to refresh a run receiving new observations. An owner mismatch returns 404. A revoked project grant returns 403. The database records a request ID, outcome, actor and target before releasing data. If the access write fails, the endpoint returns 503. The response has `Cache-Control: no-store`.

Reads apply the configured observation age immediately. Schedule `SELECT paradise_trace.expire_inspections()` as the database owner to physically delete expired observations and expired access records. The owner can erase a run's observation rows using its exact run ID while retaining access history on its own schedule. Apply corresponding retention at private observability backends and to backups. Each archive retains its contents until the site's separately controlled expiry. Trace registration and routing metadata have their own lifecycle.
