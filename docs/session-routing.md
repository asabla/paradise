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

Build the worker command with `go build ./cmd/paradise-release-worker`. Use a
trusted project operator's Kubernetes context. The source Agent and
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
