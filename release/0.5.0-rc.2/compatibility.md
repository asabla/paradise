# v0.5.0-rc.2 compatibility

## Installation

| Component | Qualified configuration |
| --- | --- |
| Kubernetes | The full disposable-cluster suite uses K3s v1.37.3-k3s1 with k3d 5.9.0. A separate upstream Kubernetes v1.37.4 cluster exercises strict admission, managed Deployment rollout, Pod replacement and suspension. |
| Packaging | Helm 4.3.3. Linux amd64 control-plane and framework-host images. The Go 1.27.5 CLI and operator release tools are packaged for Linux amd64 and arm64. The cluster integration runner uses Linux amd64. |
| Build environment | Dependency locks and container base digests are part of each starter. The checkout pins its development Go and Node versions. Framework images select their own interpreter and SDK. |

See the [installation guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/helm-install.md), [cluster qualification](https://github.com/asabla/paradise/pull/189) and [quickstarts](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/quickstarts.md).

## Project portal and release operations

Helm can enable the portal and signed release services. Site operators supply the project credential files, policy and trust configuration, and apply the database migrations from the matching operator archive. Staging and offline evaluation use the packaged operator tools. [Helm configuration](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/helm-install.md) · [Session routing](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/session-routing.md)

Per-case comparisons show recorded outcomes and fingerprints for decisions with compatible evidence. An existing eligible decision can receive a comparison by recollecting its exact evidence while the routing revision and policy are current. Checkpoint history is available to the exact session owner through the configured project runtime store. Older revisions become discoverable after a successful continuation registers the session. A recovery row records a continuation that loaded the previous checkpoint and committed a revision from a different host instance. [Evaluation evidence](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/offline-evaluation.md) · [Checkpoint history](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/checkpoint-storage.md)

## Framework profiles

| Starter | Qualified SDK | Execution and recovery |
| --- | --- | --- |
| CrewAI | Python, CrewAI 1.15.51 | Native offline workflow in the authenticated framework host. The signed deployment exercise edits and publishes a second revision. |
| LlamaIndex | Python, Workflows 2.26.1 | Native event-driven workflow. The workspace profile can read the digest of an assigned document through OpenShell. |
| Pydantic AI | Python, pydantic-ai-slim 2.80.0 | Native application with a project model gateway. Completed conversation state is supplied to the next turn. |
| Vercel AI SDK | TypeScript, AI SDK 7.1.3 | Native model calls through the project gateway. The host owns authorization, cancellation and run events. |
| OpenAI Agents SDK | Python 0.27.0 and TypeScript 0.23.2 | Both native SDKs use project-controlled model access. The recovery fixture verifies the previous turn in a new Pod. |
| Google ADK | Python 2.16.0 | Native agent and session data. The recovered conversation is verified through a subsequent gateway call. |
| Microsoft Agent Framework | Python agent-framework-core 1.27.0 and .NET 11 with Microsoft.Agents.AI 1.29.0 | Each native SDK runs behind the authenticated host and initializes a new worker for recovery. |
| LangGraph | Python 1.3.0 | Typed graph channels survive a completed turn and Pod replacement. The PostgreSQL saver has separate tests for interrupts, restart and project isolation. |
| Deep Agents | Python 0.7.47 | The bundled agent reads one fixed document. The OpenShell profile retains workspace state across stop and resume. |
| Claude Agent SDK | Node, 0.3.337 | The isolated native subprocess uses a private transcript volume and an operator-approved Messages endpoint. CI uses a loopback Messages transport and tests streaming, tool consent, refusal and checkpoint recovery. A hosted Claude endpoint requires a licensed site account. |
| Eve | Node, Eve 1.10.0 with Workflow World Postgres 5.6.1 | The native application owns its session, schedule and deployment-specific workflow queues. The Paradise channel checks identity and project grant. An approved document tool uses its assigned OpenShell workspace. |
| Custom OCI | Go reference and the versioned runtime protocol | The minimal starter provides health and discovery. A custom implementation advertises the operations and persistence modes it serves. |

The framework host advertises service, job and session capabilities at runtime. Recovery of a completed checkpoint requires the configured project store. A process-only profile loses its run state when the host exits. Self-hosted Eve uses its own HTTP session and Workflow interfaces. Read the [runtime contract](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/runtime-protocol.md), [framework host guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/framework-worker.md), [Claude guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/claude-worker.md) and [Eve guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/eve-runtime.md).

## Inference, interoperability and site settings

The in-cluster CPU qualification runs vLLM 0.35.0 with the pinned SmolLM2-135M-Instruct weights. Native adapter fixtures also use controlled provider responses to exercise cancellation, disconnects, invalid replies and known token counts. The external-provider path requires explicit credentials, endpoint, budget and site qualification. [Model gateway](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/local-inference.md)

A2A 1.0 supports the documented single-text-part HTTP+JSON task flow. AG-UI serves the documented user text and server-sent event flow. MCP connections use explicitly granted read-only operations. See the per-operation [protocol matrix](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/protocol-clients.md) and [MCP configuration](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/mcp-connections.md).

Operators choose trusted issuers, project assignments, storage classes, retention periods, allowed external destinations, backup schedules and recovery objectives. Recovery drills use synthetic data on independent storage. Size those targets against the site's own workload and restore measurements. [Project recovery](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/project-backups.md) · [Upgrade and rollback](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/upgrade-runbook.md)
