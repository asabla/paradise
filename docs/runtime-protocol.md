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
