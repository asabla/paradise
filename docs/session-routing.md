# Session release bindings

Install `config/routing/v1.sql` as the owner of the project's checkpoint
database. Provide separate login roles for the trusted promotion service and
session router. Keep both credentials out of workload Pods.

```sh
psql "$OWNER_DSN" -X -v ON_ERROR_STOP=1 -v project_name=alpha \
  -v project_database=alpha_state -v writer_role=alpha_writer \
  -v operator_role=alpha_operator -v router_role=alpha_router \
  -f config/routing/v1.sql
```

The operator stages a release with the source Agent UID, immutable AgentRelease
UID and the UID of that release's worker. Repeating the same stage is safe.
Before promoting, the operator must verify the live object's ownership, current
readiness, runtime protocol and signed image evidence. Pass the observed
routing revision (initially zero) to `promote`. Read the new revision from its
return value. A stale revision fails and requires a fresh observation. Use the
same operation to roll back new traffic to a previous, ready worker.

After authenticating and authorizing the caller, the router calls
`bind_session(agent, session)`. The first call selects the promoted release.
Every later call returns the original release and worker UIDs, including after
a router or database restart. Resolve and verify that worker before sending a
request. An unavailable worker makes the session unavailable. Reusing an
ended session UUID fails. Only an authoritative terminal event should trigger
`finish_session`. The operator can retire a release once it has no active
sessions and is no longer the current target. Retire the binding before
deleting the exact Kubernetes worker. Routing records survive worker cleanup.

Each project has its own database. Row locks on the source Agent serialize
promotion, binding, completion and retirement. The workload checkpoint
writer has no routing grants. The database functions serve trusted control
plane callers. Kubernetes observations and verification happen in those callers.

## Stage and observe a Kubernetes service

Use `paradise-release-worker` from the [verified release tools bundle](candidate-publication.md)
or build it with `go build ./cmd/paradise-release-worker`. Use a trusted project
operator's Kubernetes context. The source Agent and
AgentRelease must exist in the same project namespace. Retain the returned
worker UID when registering the route.

```sh
./paradise-release-worker --context "$KUBE_CONTEXT" --namespace "$NAMESPACE" \
  --release "$RELEASE" --release-uid "$RELEASE_UID" stage > worker.json
./paradise-release-worker --context "$KUBE_CONTEXT" --namespace "$NAMESPACE" \
  --release "$RELEASE" --release-uid "$RELEASE_UID" \
  --worker-uid "$(jq -er .workerUID worker.json)" ready
```

Staging creates an independent Agent with the release's exact specification
and a release-specific name. Its Pods use the normal reconciler, project
admission, quota and isolation policies. A credential grant for the source
Agent does not match this worker's UID. The worker survives deletion of the
source or release record. Clean up the observed worker after successful route
retirement. Restrict changes to these managed Agents to the platform operator.

A ready observation checks the release, source and worker UIDs, the exact
workload settings and current controller generation. Recheck signed evidence
and runtime compatibility before promotion. Stage returns a conflict if a
worker already exists. Recover the original returned UID from the trusted
operator's request record before retrying readiness or registering a route.

## Register, promote and resolve a session

Install `config/routing/instances-v1.sql` after the initial routing migration
with the same project, database, operator and router role settings. Use
`paradise-route` from the verified release tools bundle or build it with
`go build ./cmd/paradise-route`.

```sh
route=(./paradise-route --context "$KUBE_CONTEXT" --project "$PROJECT"
  --project-policy "$PROJECT_POLICY" --issuer "$ISSUER" --agent-uid "$AGENT_UID"
  --artifact-policy "$ARTIFACT_POLICY" --trust-dir "$PUBLIC_TRUST_DIRECTORY")
worker=(--release-uid "$RELEASE_UID" --worker-uid "$WORKER_UID")
"${route[@]}" --database "$OPERATOR_CONNECTION_FILE" "${worker[@]}" register
"${route[@]}" --database "$OPERATOR_CONNECTION_FILE" "${worker[@]}" --revision 0 promote
"${route[@]}" --database "$ROUTER_CONNECTION_FILE" --session "$SESSION_UUID" resolve
```

The operator connection registers ready workers and changes the promoted
release. Promotion and rollback both require the observed routing revision,
the exact worker and release UIDs, current readiness and verification of the
recorded signed provenance. Resolve uses the router connection and rechecks the
worker before returning its Pod name, Pod UID and runtime container ID. The
first successful assignment pins the process. A replacement Pod or a restarted
container cannot implicitly take over an existing session. A missing original
instance leaves the session unavailable for explicit framework recovery.

Call `finish` with the original session and release UIDs after the authoritative
run lifecycle reports termination. Use `retire` with the operator connection and
the release and worker UIDs. It commits retirement before deleting the worker
with Kubernetes UID and resource-version preconditions. A retry can complete
cleanup after a process interruption. Grant the control-plane identities only
the database functions and namespaced Kubernetes access each operation needs.
These commands take trusted platform inputs. They are intended for operators
and authenticated platform services.

## Restore a previous promotion

After installing the release gates, apply `config/routing/rollback-v1.sql` with the project database, project name and a new dedicated `rollback_role` login. The login can inspect historical rollback targets and request a rollback through the gate. The previously promoted worker must still be staged, and a new decision must match the current routing revision, policy epoch, image and provenance. The caller must independently recheck the live worker, signed evidence and project operator identity before requesting the change. A transaction records the verified actor and previous release together with the new routing revision. Existing sessions keep their original binding.

The project API can expose this capability with `--rollback-database-file /routing/rollback.dsn`, the signed deployment project and its trust configuration. Bind the namespace rules in `config/project-reader/rollback-role.yaml` to the API account and apply `config/audit/rollback-v1.sql` after the deployment and any optional settings audit migrations. The dedicated database connection must authenticate as the rollback login.

Run `paradise rollback AGENT` to inspect the source Agent UID, current routing revision, historical release and worker UIDs, and fresh evaluation decisions. An absent decision requires a new evaluation against the current gate. Copy the chosen identifiers and the observed revision into a JSON file using the shape below.

```json
{"agentUID":"<source UUID>","releaseUID":"<previous release UUID>","workerUID":"<ready worker UUID>","decision":"<current decision UUID>","revision":2}
```

After reviewing the target, run `paradise rollback --apply reviewed.json AGENT`. The API rechecks the live worker, signed evidence, operator grant and evaluation decision. It returns the accepted routing revision. An existing session continues on its pinned worker. After an ambiguous response, retry the same reviewed decision or inspect the current revision.

On the Agent's Releases page, project operators can inspect the current routing revision and review a previous release. The review shows its image digest, provenance and evaluation decision. Type the release UID to enable the final action. Refresh after a conflict or an unavailable response to see the committed routing state.
