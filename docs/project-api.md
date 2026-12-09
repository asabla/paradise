# Project API reference

Generated from the [OpenAPI contract](../api/http/v1/openapi.json). Requests use a Keycloak bearer access token.

## `GET /v1/identity`

Read the authenticated issuer and subject.

| HTTP status | Response |
| --- | --- |
| 200 | `Principal` |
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
| 200 | `CatalogPage` |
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
| 200 | `AgentDefinition` |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 503 | The project policy or storage is unavailable. |

## `GET /v1/projects/{project}/agents/{agent}/status`

Read one Agent’s generation and recorded rollout status.

| Parameter | Location | Meaning |
| --- | --- | --- |
| `project` | path | Administrator-configured project name. |
| `agent` | path | Name of the Agent in the authorized project. |

| HTTP status | Response |
| --- | --- |
| 200 | `RolloutStatus` |
| 401 | A valid API access token is required. |
| 403 | The caller has no project grant for this operation. |
| 404 | The Agent does not exist in the authorized project. |
| 503 | The project policy or storage is unavailable. |
