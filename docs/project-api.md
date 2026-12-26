# Project API reference

Generated from the [OpenAPI contract](../api/http/v1/openapi.json). Requests use a Keycloak bearer access token.

## `GET /v1/identity`

Read the authenticated issuer and subject.

| HTTP status | Response |
| --- | --- |
| 200 | `Principal` Successful read. |
| 401 | A valid API access token is required. |

## `GET /v1/projects/{project}/agents`

Page through the project’s Agent definitions and rollout observations.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `limit` | query | Maximum number of entries to return. |
| `cursor` | query | Continuation from the preceding page in this project. |

| HTTP status | Response |
| --- | --- |
| 200 | `CatalogPage` Successful read. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 410 | The list snapshot has expired. Restart pagination. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}`

Read one Agent definition.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

| HTTP status | Response |
| --- | --- |
| 200 | `AgentDefinition` Successful read. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 503 | The project policy or storage is unavailable. |

## `PUT /v1/projects/{project}/agents/{agent}/deployment`

Validate or apply a signed source Agent manifest.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `dryRun` | query | Set true to verify the signature and submit a Kubernetes server-side dry run. |
| `If-None-Match` | header | Set * to request a new Agent. |
| `X-Agent-UID` | header | Current immutable Agent UID for an update. |
| `If-Match` | header | Quoted current Kubernetes resource version for an update. |
| `X-Paradise-Expected-Provenance` | header | Require the provenance digest observed during deployment preview. Changed evidence returns 409. |

Send a `AgentDefinition` JSON body. Supply the complete manifest for the named source Agent. Use a create-only condition or current update preconditions.

| HTTP status | Response |
| --- | --- |
| 200 | `DeploymentReceipt` Applied to the API server or validated in dry-run mode. Rollout status is read separately. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `Error` Name or preconditions changed. |
| 413 | `Error` Manifest exceeds the request limit. |
| 422 | `Error` Signature, provenance, policy or admission rejected the manifest. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/promotion`

Read current gate decisions for staged, never-promoted candidate workers for a project operator.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

| HTTP status | Response |
| --- | --- |
| 200 | `PromotionOptions` Current project routing record. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `WorkspaceError` The observed release or gate changed. |
| 503 | The project policy or storage is unavailable. |

## `POST /v1/projects/{project}/agents/{agent}/promotion`

Promote a gated candidate for new sessions at the observed routing revision.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `Origin` | header | Exact configured portal origin. |

Send a `PromotionRequest` JSON body. Use the exact new candidate release, worker and gate decision for the observed routing revision.

| HTTP status | Response |
| --- | --- |
| 200 | `RollbackReceipt` Current project routing record. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `WorkspaceError` The observed release or gate changed. |
| 422 | `WorkspaceError` Signature or provenance verification failed. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/promotion/comparisons/{decision}`

Read the recorded per-case scores and evidence fingerprints for a current candidate decision.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `decision` | path | Exact current candidate gate decision ID. |

| HTTP status | Response |
| --- | --- |
| 200 | `GateCaseComparisons` Recorded case comparisons. An empty array indicates incompatible or incomplete evidence. Null indicates no comparison for this current candidate. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `WorkspaceError` The observed release or gate changed. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/releases`

List immutable release records for the current Agent UID in the authorized project.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `limit` | query | Maximum number of entries to return. |
| `cursor` | query | Continuation from the preceding page in this project. |

| HTTP status | Response |
| --- | --- |
| 200 | `ReleasePage` Successful read. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 410 | The list snapshot has expired. Restart pagination. |
| 503 | The project policy or storage is unavailable. |

## `POST /v1/projects/{project}/agents/{agent}/retirements`

Submit or poll an audited Agent retirement. Requires the opt-in retirement endpoint and an operator grant. Persistent data is retained.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `Idempotency-Key` | header | Canonical lowercase nonzero UUID. Reuse it with the original project, identity, target and preconditions to poll or retry. |

Send a `RetirementPreconditions` JSON body. Send the exact uid and resourceVersion from an authorized rollout status read. The body limit is 4096 bytes.

| HTTP status | Response |
| --- | --- |
| 200 | `RetirementReceipt` Retirement completed. |
| 202 | `RetirementReceipt` Retirement queued or in progress. |
| 400 | `RetirementError` Invalid request body, target or idempotency key. |
| 401 | A valid API access token is required. |
| 403 | `RetirementError` The caller lacks the project operator grant. |
| 409 | `RetirementError` Target precondition failed, the key was reused with different input, or the worker rejected the retirement. |
| 503 | `RetirementError` Audit or project backend unavailable. Retry with the same key and preconditions. |

## `GET /v1/projects/{project}/agents/{agent}/revisions`

List the retained Deployment revisions observed for this Agent, including the runtime image and recorded ready replica count.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |
| `limit` | query | Maximum number of entries to return. |
| `cursor` | query | Continuation from the preceding page in this project. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkloadRevisionPage` Successful read. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 410 | The list snapshot has expired. Restart pagination. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/rollback`

Read prior promoted workers and current gate decisions for a project operator.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

| HTTP status | Response |
| --- | --- |
| 200 | `RollbackOptions` Current project routing record. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `WorkspaceError` The observed release or gate changed. |
| 503 | The project policy or storage is unavailable. |

## `POST /v1/projects/{project}/agents/{agent}/rollback`

Apply a gated rollback for new sessions at the observed routing revision.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

Send a `RollbackRequest` JSON body. Use the exact previously promoted release and a decision for the observed revision.

| HTTP status | Response |
| --- | --- |
| 200 | `RollbackReceipt` Current project routing record. |
| 400 | The page request is invalid. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 409 | `WorkspaceError` The observed release or gate changed. |
| 422 | `WorkspaceError` Signature or provenance verification failed. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/status`

Read one Agent’s generation and recorded rollout status.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

| HTTP status | Response |
| --- | --- |
| 200 | `RolloutStatus` Successful read. |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/workspaces/{session}`

Read the owner’s workspace request and observed state.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `session` | path | Canonical session UUID within the project. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkspaceState` Current request and observed state. |
| 400 | `WorkspaceError` Invalid session or request body. |
| 401 | A valid API access token is required. |
| 403 | `WorkspaceError` The caller lacks the project operation. |
| 404 | `WorkspaceError` The workspace is unavailable to this owner. |
| 503 | `WorkspaceError` Audit or workspace storage is unavailable. |

## `PUT /v1/projects/{project}/workspaces/{session}`

Create or retrieve the owner’s workspace request.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `session` | path | Canonical session UUID within the project. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkspaceState` Current request and observed state. |
| 400 | `WorkspaceError` Invalid session or request body. |
| 401 | A valid API access token is required. |
| 403 | `WorkspaceError` The caller lacks the project operation. |
| 404 | `WorkspaceError` The workspace is unavailable to this owner. |
| 503 | `WorkspaceError` Audit or workspace storage is unavailable. |

## `POST /v1/projects/{project}/workspaces/{session}/resume`

Request that the owner’s workspace resume.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `session` | path | Canonical session UUID within the project. |
| `X-Workspace-UID` | header | Exact workspace request UID. |
| `If-Match` | header | Quoted Kubernetes resource version from the last read. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkspaceState` Current request and observed state. |
| 400 | `WorkspaceError` Invalid session or request body. |
| 401 | A valid API access token is required. |
| 403 | `WorkspaceError` The caller lacks the project operation. |
| 404 | `WorkspaceError` The workspace is unavailable to this owner. |
| 409 | `WorkspaceError` The target identity, revision or terminal state prevents this change. |
| 503 | `WorkspaceError` Audit or workspace storage is unavailable. |

## `POST /v1/projects/{project}/workspaces/{session}/retire`

Retire the exact project workspace as an operator.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `session` | path | Canonical session UUID within the project. |
| `X-Workspace-UID` | header | Exact workspace request UID. |
| `If-Match` | header | Quoted Kubernetes resource version from the last read. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkspaceState` Current request and observed state. |
| 400 | `WorkspaceError` Invalid session or request body. |
| 401 | A valid API access token is required. |
| 403 | `WorkspaceError` The caller lacks the project operation. |
| 404 | `WorkspaceError` The workspace is unavailable to this owner. |
| 409 | `WorkspaceError` The target identity, revision or terminal state prevents this change. |
| 503 | `WorkspaceError` Audit or workspace storage is unavailable. |

## `POST /v1/projects/{project}/workspaces/{session}/stop`

Request that the owner’s workspace stop.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `session` | path | Canonical session UUID within the project. |
| `X-Workspace-UID` | header | Exact workspace request UID. |
| `If-Match` | header | Quoted Kubernetes resource version from the last read. |

| HTTP status | Response |
| --- | --- |
| 200 | `WorkspaceState` Current request and observed state. |
| 400 | `WorkspaceError` Invalid session or request body. |
| 401 | A valid API access token is required. |
| 403 | `WorkspaceError` The caller lacks the project operation. |
| 404 | `WorkspaceError` The workspace is unavailable to this owner. |
| 409 | `WorkspaceError` The target identity, revision or terminal state prevents this change. |
| 503 | `WorkspaceError` Audit or workspace storage is unavailable. |
