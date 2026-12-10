# Browse project agents

Start `paradise-api` with its usual verified issuer, audience, project policy and Kubernetes credentials, and add `--portal`. Open `/projects` on the API origin and select one of the projects assigned to your verified identity. Put this listener behind the site's signed-in HTTPS gateway. Configure the gateway to pass the current user's Keycloak access token for the API audience in the Authorization header, and to discard client-supplied identity headers. The portal uses the same project grants and Kubernetes reads as the JSON API. The standalone reference portal remains available through `paradise-portal`.

The agent list shows readiness for the observed generation. Filter names within the current page or follow the next page of the Kubernetes snapshot. Open an agent to browse its release records or workload revisions. Expand a record to inspect its immutable identity and image. Release records document an artifact associated with an agent. Deployment revision numbers describe a workload's rollout history.

The API-hosted portal opens a named project's overview by default. Workload
counts describe only the current catalog page (before the local name filter);
they distinguish observed ready, observed not ready, and missing or stale
readiness. They do not represent project-wide availability, run outcomes or
release approval. The Agents destination preserves the paginated catalog;
open an Agent to inspect its release records and workload revisions. Runs
appears when the project has a configured run explorer. The separate
administrator process continues to serve Settings under its own authorization
and origin. The standalone reference portal does not offer project operations.

Agent overview shows the desired deployment definition and a separate
controller observation from the same authorized API reads. It marks stale
conditions and retains the observed and current generation numbers; the two
reads are not an atomic snapshot of a changing deployment.

Project selection is an authenticated read of the current project policy. It lists only names covered by the caller’s existing definition-read grant; opening a project or agent performs its normal fresh authorization check. No namespace mapping or other users’ assignments are included.

When workspace support is enabled, Sessions provides an owner-scoped
workspace directory and lookup by session ID. Upgrade the AgentWorkspace CRD
and requester Role (or Helm chart) together to enable exact owner field
selection and inventory reads. The API lists only the verified caller’s
records in the policy-selected namespace, with an owner-bound continuation.
Workspaces without retained run observations still appear in the inventory. Stop and resume
use the same reviewed lifecycle requests as the run detail view. The
requested state and observed phase remain separate; the portal does not
infer checkpoint durability, release pinning or session completion from a
workspace status response. Run observations show exact retained timestamps
and relative duration within the filtered page, not whole-run timing.

## Runtime invocation workbench

The workbench is opt-in per Agent. Configure the project API with
`--portal-workbench-map /etc/paradise/workbenches.json` containing only
administrator-selected project and Agent names:

```json
{"projects":{"alpha":["document-assistant"]}}
```

Configure the site's authenticated HTTPS gateway to route
`/workbench/runtime/alpha/document-assistant/runtime/v1/…` to the approved
runtime service for that exact project and Agent (strip the prefix
`/workbench/runtime/alpha/document-assistant`). The gateway must issue the
verified current user's access token for the runtime's own configured audience,
discard untrusted client identity headers, and reject cross-origin mutations
using the exact site origin and same-origin fetch metadata. Do not forward the
API audience token to a different audience or use a shared service-account
token. The project API neither proxies runtime requests nor accepts arbitrary
runtime destinations. The runtime still performs its existing project and
owner authorization; the configured mapping does not itself grant execution.

The Test run tab negotiates actual runtime capabilities, accepts the framework's
JSON input and submits one explicit invocation. Inspect results and refresh the
reported state; a lost response is not retried automatically. For a previously
known run, enter its ID. A session profile can use a known owned session. The
configured route is responsible for preserving release/session binding; the UI
does not claim a release identity unless the retained-run store confirms it.

## Candidate promotion

Install `config/routing/promotion-portal-v1.sql` after the existing gates
migration as the project database owner, with a new dedicated
`promotion_role` login, and apply `config/audit/promotion-v1.sql` after the
last lifecycle audit migration. Configure the usual signed deployment and
portal review origin/key settings plus
`--promotion-database-file /run/project/promotion-dsn`. The promotion login
can inspect current candidate decisions and invoke only the gated candidate
wrapper; it cannot write gate evidence, review decisions or call the bare
promotion function. Only project operators can see or apply the new
candidate controls. The operation verifies the exact source, release and
worker UIDs, current signed evidence and live readiness before rechecking the
current grant and invoking the existing gate. Promotion of an already-promoted
release belongs to the separately configured rollback path.

To enable designated reviews, use `--portal-gate-reviews` and configure the
identity-aware HTTPS gateway to route
`/workbench/release-review/alpha/v1/projects/alpha/release-gates/ID/reviews`
to the project's existing `paradise-gate-review` service, stripping
`/workbench/release-review/alpha`. As with runtime routes, the gateway must
obtain the current caller's token for that service's own audience and reject
cross-origin writes. The portal displays the recorded gate state, reason and
exact evidence/job identities, and requires the exact decision ID and a
review reference. The separate service and database enforce designated
reviewer and override grants. The browser cannot approve a hard failure,
fabricate evaluation evidence or trigger promotion without the current gate.
