# 0001 · Platform boundaries and compatibility

**Status** · Accepted foundation from PR #1. The compatibility fixture records
the shipped local CLI behavior. The remaining service boundaries below are
design commitments for v0.5.

| Boundary | Invariant | Compatibility and migration |
| --- | --- | --- |
| Deployment API | The Go CLI validates one strict `agents.paradise.dev/v1alpha1` Agent. The operator supplies its destination namespace separately. The renderer emits a Kubernetes List. | Retain a copy of the original input under `internal/contract/testdata/v1alpha1`. Read it through the public parse/render path. A changed field meaning or an incompatible required field needs a new version, an explicit conversion and old/new reader tests. #23 owns the installed CRD and status contract. |
| Runtime | The agent image owns framework code. The local fixture runs as a non-root HTTP process and serves `GET /healthz`. A framework profile names a packaging target. | Keep health checks compatible for existing images. #29 defines the first invocation protocol and capability negotiation. Test each advertised behavior against the actual adapter before listing support. |
| State | Persistent sessions, workflow checkpoints and release records have different lifetimes. Each service needs explicit ownership of its records and migrations. | #45 owns PostgreSQL migration and checkpoint compatibility. Before changing persisted state, identify readers, writers and the restore point. Exercise the old reader on the rollback path or document the required restore. |
| Tenancy | The platform must derive tenant scope from verified identity and carry it into storage and workload access. The current CLI receives an operator-selected namespace. | #22 and #31 own identity mapping and isolation. Owner-approved access examples must survive any role or tenant identifier migration. The existing CLI namespace field supplies no evidence of authorization. |
| Sandbox | A developer runtime and its sandbox have separate trust boundaries. Provider operations belong behind an authenticated ownership check. | #38 and #46 own OpenShell installation and lifecycle. Pin and test provider compatibility before adding an execution profile. #47 owns the recovery contract for persistent workspaces. |

## Dependency and ownership rules

Use the component stewards in [engineering rigor](../engineering-rigor.md)
when a change crosses a boundary. The platform CLI and control plane consume
versioned contracts. Framework dependencies stay in their adapters. A fixture
can remain a standalone application until a real consumer needs a shared
interface.

Record a superseding numbered decision when changing an invariant. Link the
affected release issues, owners' expected results, supported versions and the
conversion or recovery evidence. The authorization matrix, trust anchors,
network destinations, retention periods and release gate thresholds still
require owner decisions in the relevant issues.
