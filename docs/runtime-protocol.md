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
