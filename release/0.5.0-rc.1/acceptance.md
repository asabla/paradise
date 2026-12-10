# v0.5.0-rc.1 acceptance record

The milestone covers 64 work items. Each work item links its acceptance evidence, including the relevant pull requests and workflow logs. The release tracker records the workstream decisions. [Milestone](https://github.com/asabla/paradise/milestone/1) · [Release tracker](https://github.com/asabla/paradise/issues/2)

| Boundary | Evidence a reviewer can reproduce |
| --- | --- |
| Installation and upgrades | The clean-checkout walkthrough builds the offline starter and installs the chart. The upgrade drill keeps a session open across two versions, restores the audit database and exercises rollback. Upstream Kubernetes v1.37.4 independently checks admission and replacement. [Quickstarts](https://github.com/asabla/paradise/pull/190) · [Upgrade drill](https://github.com/asabla/paradise/pull/166) · [Upstream cluster](https://github.com/asabla/paradise/pull/189) |
| Tenancy and credentials | Two real projects use the same session ID in separate databases. The cluster verifies denied foreign access and rotation of a projected credential in a running Pod. [Project isolation](https://github.com/asabla/paradise/issues/31) · [Credential rotation](https://github.com/asabla/paradise/pull/111) |
| Durable state and recovery | Restore a project database and immutable artifact bytes on fresh storage, exercise denial and corruption, restore cluster identity and reread the workspace. [Database and objects](https://github.com/asabla/paradise/pull/154) · [Cluster and workspace](https://github.com/asabla/paradise/pull/156) |
| Native framework execution | Package real framework applications and exercise authenticated calls, run events, failure and cancellation. Durable profiles add process or Pod replacement and a subsequent turn. Eve and Claude use dedicated native qualification suites. [Framework acceptance](https://github.com/asabla/paradise/issues/3) · [OpenShell integration](https://github.com/asabla/paradise/issues/44) · [Compatibility matrix](compatibility.md) |
| Source to release | The CLI initializes, builds and publishes edited CrewAI, LlamaIndex and Pydantic applications. The project API verifies signed artifacts and provenance. Portal tests confirm the observed revision, permissions and failed-build recovery. [Signed journeys](https://github.com/asabla/paradise/pull/196) · [Developer release workflow](https://github.com/asabla/paradise/issues/62) |
| Observability and evaluation | Bind observations to verified project/run identity, check denied and failed outcomes, simulate collector and provider loss, and attribute observed token usage. Evaluate immutable candidates against explicit gates and retain the evidence for rollback. [Trace correlation](https://github.com/asabla/paradise/issues/52) · [Adapter observations](https://github.com/asabla/paradise/issues/50) · [Evaluation gates](https://github.com/asabla/paradise/pull/150) · [Gated rollback](https://github.com/asabla/paradise/pull/186) |
| Operator workflows | Browser tests check project scope, accessible keyboard actions, exact confirmation, denied mutations and agreement with authoritative state. [Settings](https://github.com/asabla/paradise/issues/60) · [Run inspection](https://github.com/asabla/paradise/issues/61) |

## Distribution and verification

The release workflow checks the reviewed main SHA and open milestone items. It builds the CLI, images and chart, emits SPDX inventories, verifies the Sigstore signatures, attests build provenance and exercises the published chart and control-plane digest on a disposable cluster before creating the prerelease. The signed checksum manifest covers the release reports and immutable OCI references. The publication run and release record identify the exact source revision. [Verification commands](https://github.com/asabla/paradise/blob/v0.5.0-rc.1/docs/candidate-publication.md) · [Publication record](https://github.com/asabla/paradise/issues/64)

## Integrated qualification

These workflows passed on the integrated implementation at [62393227d160](https://github.com/asabla/paradise/commit/62393227d160cdcefa95c850b0c54423a7a36f10). The candidate adds this acceptance record. Its signed `SOURCE_REVISION` identifies the publication commit.

| Qualification | Passing jobs | Evidence |
| --- | ---: | --- |
| Framework workers | 11 | [Run 48455843315](https://github.com/asabla/paradise/actions/runs/48455843315) |
| OpenShell and workspace lifecycle | 1 | [Run 48455866099](https://github.com/asabla/paradise/actions/runs/48455866099) |
| Native Eve and PostgreSQL | 1 | [Run 48455889470](https://github.com/asabla/paradise/actions/runs/48455889470) |
| Signed starter deployments and updates | 3 | [Run 48455914710](https://github.com/asabla/paradise/actions/runs/48455914710) |
| Owner-scoped run explorer | 1 | [Run 48455939161](https://github.com/asabla/paradise/actions/runs/48455939161) |
| Local vLLM inference | 1 | [Run 48455962311](https://github.com/asabla/paradise/actions/runs/48455962311) |
| Native Claude SDK | 1 | [Run 48456083439](https://github.com/asabla/paradise/actions/runs/48456083439) |

The repository owner authorized merging the milestone PRs and proceeding with the candidate once the implementation checks passed. The release decision covers the profiles in the compatibility matrix. Site operators choose their own retention periods, recovery objectives and external-provider credentials. The publication workflow verifies the signed artifacts and installs the candidate before creating the prerelease.
