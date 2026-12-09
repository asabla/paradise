# Architecture

## Goal

Paradise provides a common deployment and operations interface for developer-owned agents. All platform services are intended to run in Kubernetes. Cloud model providers are optional, subject to organization policy. The platform does not require Vercel-hosted services.

## Boundaries

```mermaid
flowchart TD
  A[Developer CLI / portal] --> B[Control plane]
  B --> C[Build and release service]
  C --> D[OCI registry]
  B --> E[Agent controller]
  E --> F[Agent workload]
  F --> G[Model gateway]
  F --> H[OpenShell]
  F --> I[Workflow and session storage]
  F --> J[Telemetry collector]
  J --> K[Observability and evaluation]
```

The control plane owns identity, tenancy, release authorization, the deployment catalog and lifecycle. Each framework adapter provides packaging and runtime integration. Framework execution remains inside the application, not in the shared controller.

A developer-authored runtime and an agent's sandbox are different isolation boundaries. Treat both as untrusted relative to the platform. Use separate service identities, tenant-scoped data access, admission policy, enforced network policies and appropriate workload isolation. Do not grant a developer workload access to the cluster API or platform-wide credentials. Build untrusted dependencies in isolated build workers with no production credentials. A shared sandbox service must authorize operations against the owning tenant.

## Platform implementation

Go is the implementation language for the platform CLI, API, and Kubernetes control plane. Individual agent frameworks may use their own languages; the platform communicates with them through runtime contracts.

## Framework profiles (planned)

| Profile | Frameworks |
| --- | --- |
| High-level | Eve, Claude Agent SDK, Deep Agents |
| Orchestration | LangGraph, Google ADK, Microsoft Agent Framework |
| Code-first | OpenAI Agents SDK, Pydantic AI, Vercel AI SDK |
| Custom | Container satisfying the platform runtime contract |

The categories guide developer templates; they are not separate deployment engines. Each adapter must document provider dependencies and supported durability semantics. A persistent conversation is not equivalent to durable execution.

## Shared infrastructure (planned)

- OpenShell with its Kubernetes compute driver and Kubernetes SIG Agent Sandbox controller, subject to integration validation.
- Local inference through a model gateway, with optional explicitly approved external providers.
- PostgreSQL with separate database roles and access boundaries; Eve uses a compatible Workflow Postgres backend.
- OpenTelemetry Collector, Prometheus/Grafana, and a self-hosted agent observability backend such as Langfuse.
- Evaluation Jobs that invoke the candidate artifact using test data, mock integrations and isolated credentials.

Telemetry content capture defaults to off. Tenant attribution comes from verified identity, not user-supplied trace metadata. Do not use high-cardinality run identifiers as Prometheus labels. Evaluation results must record the image digest, dataset version, evaluator version and model version. Evaluators should not make changes to production services.

## Release sequence (planned)

1. Validate submitted metadata and authorize the tenant.
2. Build or accept an approved image; scan, sign and record the digest.
3. Deploy an isolated candidate and run evaluations.
4. Approve promotion using explicit release criteria.
5. Reconcile the approved target state and register its endpoint.
6. Observe and evaluate production performance; retain compatible previous versions for sessions that still require them.

## Implementation milestones

- [x] Validate a minimal framework-neutral deployment contract and render resource manifests.
- [ ] Add runtime contract conformance tests and a real benign reference agent.
- [ ] Add Kubernetes controller and status reconciliation, admission, authorization and a local test cluster.
- [ ] Implement and test Eve packaging and the OpenShell sandbox adapter.
- [ ] Add version-aware state and deployment routing.
- [ ] Add telemetry transport, tenant-scoped observability and offline evaluation gates.
- [ ] Add other framework adapters and developer portal.

This roadmap is intentionally incremental. No external service is provisioned by the initial CLI.

## Decision records

[0001 · Platform boundaries and compatibility](decisions/0001-platform-boundaries.md)
records the compatibility obligations of the merged foundation and identifies
the issues that own later protocol and storage decisions.

[0002 · Runtime resource ownership](decisions/0002-runtime-resource-ownership.md)
records the ownership relationship used to distinguish runtime cleanup from
retained state during Agent retirement.
