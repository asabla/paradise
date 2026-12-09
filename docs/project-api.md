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
