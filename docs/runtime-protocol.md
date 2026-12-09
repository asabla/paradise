# Runtime discovery v1

`GET /healthz` checks liveness. `GET /readyz` returns a successful HTTP status
when the runtime is ready to receive traffic. The reference fixture returns
204. A readiness probe establishes availability. Execution profiles and
optional operations come from `GET /runtime/v1/capabilities`.

The discovery endpoint returns `application/json` with
`protocolVersion: "paradise.runtime/v1"` and a `profiles` array. The reference
fixture returns an empty array because it only implements probes and discovery.
A client must negotiate a mutually supported profile before invoking an adapter.

| Profile | Execution model |
| --- | --- |
| `service` | Handle an invocation in a running service. |
| `job` | Run an independently scheduled unit of work. |
| `session` | Associate successive invocations with an owned session. |

A profile names its persistence guarantee. `none` retains no execution state.
`process` retains state at most for the current process. `checkpoint` uses an
external store. Optional booleans `streaming`, `cancellation`, `approvals` and
`restartRecovery` default to false. Checkpoint storage alone provides no proof
that a particular adapter can recover. An adapter may advertise restart recovery
after a successful restore conformance test with the supported store and version.

The decoder accepts additive optional fields and rejects ambiguous duplicate
fields, duplicate profiles, unknown versions and inconsistent recovery claims.
Clients can use the [language-neutral cases](../api/runtime/v1/testdata/discovery.json)
as compatibility fixtures. The reference fixture is exercised on Kubernetes.

## Check a running adapter

Point the conformance command at the adapter and provide its expected discovery
document. For the reference image with its port forwarded to local port 18080:

```sh
go run ./quality/runtime-discovery -url http://127.0.0.1:18080 \
  -expect examples/reference-agent/capabilities.json
```

The check requires successful liveness and readiness responses from that
origin, a JSON discovery document, and matching profiles and optional
capabilities. Profile ordering and additive metadata may vary. Each request
has a five-second timeout. Invocation and checkpoint restore require separate
behavioral tests for each adapter.

## Invocation and ownership

The reference invocation host is a trusted service that executes a local echo
fixture. It needs a Keycloak issuer, an explicit audience, a project policy
and limits on retained runs and events. It uses no model provider, cluster
credentials or durable storage.

```sh
go run ./cmd/paradise-reference-runtime --issuer "$ISSUER" --audience paradise-runtime \
  --project-policy projects.json --fixture-approvals --runs-per-project 32 --events-per-run 64
```

All invocation paths begin with `/runtime/v1/projects/{project}/runs` and
require a bearer access token. Each project assignment identifies one verified
issuer and subject. The fixture accepts an input object with a string `value`
and an optional boolean `requireApproval`. Framework adapters define the
contents of their own input and result.

| Request | Successful response | Access |
| --- | --- | --- |
| POST to the collection with `{"profile":"session","input":{"value":"first"}}` | 202, run ID and status URL in Location. A new session receives an opaque ID. | Project run grant. |
| POST a subsequent session invocation with the same `session` ID | 202, new run ID. At most one run at a time changes that session. | Original session owner with a current run grant. |
| GET `/{id}` | 200, state and available session, approval or result. | Original run owner with a current run grant. |
| GET `/{id}/events?after=N` | 200, ordered server-sent events after N. The first cursor is 0. | Same as reading the run. |
| POST `/{id}/cancel` | 204, including a retry of an already accepted cancellation. | Operator in this project. |
| POST `/{id}/approvals/{approval}` with `{"allow":true}` or `{"allow":false}` | 204. The decision applies once to this pending approval. | Explicit `"runtimeApprover":true` assignment in this project. |

Service and job invocations omit the session ID. The reference host schedules
each invocation independently of the HTTP connection. For a session it passes
the previous successful result to the next invocation. An interrupted or
failed invocation leaves the last successful session result available. A
submitted run starts in `running`, may enter `paused` at an approval, then
ends in `completed`, `failed` or `cancelled`. The owner can convey the opaque
approval ID to a designated reviewer. A pending approval stays paused until
a decision or operator cancellation. Framework execution receives application
input and a control interface. Caller bearer tokens stay at the trusted host.

Each SSE frame has a numeric `id`, event type, and JSON data containing
`sequence`, `type` and optional `data`. Reconnect after the last processed
sequence. Streams close at the end of the run, at token expiry, or after
15 seconds. Closing the connection leaves the run active. A cursor older
than retained history returns 410 with code `cursor_expired`. If a consumer
falls behind during an open stream it receives an SSE `error` with that code.
An ahead-of-run cursor returns 400. Fetch the status to see a retained result.

Authentication failure returns 401, missing grants 403, missing or foreign
run/session IDs 404, and a busy session or outdated decision 409. Each project
has an independent run allowance. At capacity the host evicts the oldest
terminal run, including its session if it was that session's latest run.
If all retained runs are active, submission returns 429. All reference
profiles advertise process persistence. Restart clears these runs and sessions.
The [invocation fixtures](../api/runtime/v1/testdata/invocation.json) specify
the reference inputs, event order and session result.

On a disposable checkout cluster, `./scripts/test-runtime-pod` packages the
reference host and runs the same invocation fixtures against a restricted Pod.
Its isolated realm issues tokens for the runtime audience. The test replaces
the Pod, obtains fresh tokens and checks that the original run has expired.

### Audited runtime approvals

For a project deployment, run the operator-built Go host in a trusted container. Give the framework process its own container, with only the worker socket volume shared. Keep the Pod token automount disabled and keep the writer Secret and policy in host-only mounts. Limit inbound traffic to the authenticated runtime endpoint. A worker supplied by a project must never run in the container that holds the host's audit login.

Apply the audit migrations through `config/audit/approvals-v1.sql`. As the migration owner, create a dedicated login and run `grant-approver-host.sql` with `host_role` and `project_name`. Pass `--approval-project <project> --approval-audit-dsn-file <mounted-file>` to the host. A remote PostgreSQL connection requires verified TLS. The database derives the allowed project from the login on every insert. Removing its grant revokes new writes on existing connections. Use the existing project reader and retention policy to investigate or expire decisions.

The host records a request before releasing a paused run, then records the result. A failed initial write returns 503 and leaves the approval pending. A received record without a terminal result indicates an interrupted request. Use the response's `X-Request-ID`, the run UID and the approval UUID to investigate. The record includes the verified actor and the allow or deny operation. Prompts, results and tokens are excluded. A host without audit configuration advertises approvals as unavailable. The explicitly selected `--fixture-approvals` mode exists for the offline process-local conformance examples.

### Continue a completed session after restart

The authenticated Go host can store the last successful JSON result in an operator-provisioned project checkpoint database. Apply `config/state/v1.sql`, give only the trusted host its restricted project writer, and set `--session-database-file`, `--session-project` and `--session-release-uid` together. Use verified TLS for a remote database. Isolate the framework process from host credentials. This mode advertises checkpoint persistence only on the session profile.

A turn must commit its checkpoint before it can report completion. The previous checkpoint is retained on failure or cancellation. The storage key binds project, immutable release, verified issuer, subject and runtime session UUID. Concurrent requests for the same session receive a conflict while a turn is active. The host reads only the most recent version of its bounded result format. A fresh host serving the same release can continue with the original session UUID. Earlier run handles, approval pauses and event cursors are process-local. Continuing a session does not repeat interrupted external work. Configure database backup, retention and storage access for the application's result content.
