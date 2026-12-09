# Guarded Agent retirement

Enable retirement in a controller namespace by installing both CRDs in
`config/crd`, applying `config/retirement/controller.yaml` in that namespace
and adding `--enable-retirement` to the controller arguments. It adds delete
permission only for Agents and their four runtime resource kinds.

Apply `config/retirement/operator.yaml` separately. Bind this namespace Role
only to identities authorized to retire Agents. It allows creating and
reading requests and reading the source Agent. Workload service accounts do
not receive the role.

Read the target Agent and inspect its identity, resource version and current
rollout observation. Submit the exact values from the revision you intend to
retire. An example request follows.

```yaml
apiVersion: agents.paradise.dev/v1alpha1
kind: AgentRetirement
metadata:
  name: retire-forecast-1
spec:
  agent: forecast
  uid: "b2e2f5f8-f719-4820-bcb5-e733d2794682"
  resourceVersion: "4217"
```

The target is immutable. A mismatched UID or revision produces Rejected and
leaves the live Agent in place. The controller first records Prepared with
the observed runtime account UID. It submits an orphan deletion with both
preconditions and waits for that Agent UID to disappear. It then removes
the old account's Deployment, Service and NetworkPolicy before removing
the account. Each delete checks the live UID and resource version. A
replacement under the same name survives. The workload's network policy
remains until the Deployment is gone. Checkpoint data is outside the
worker's deletion permissions.

Read `status.phase` and `status.reason` on the request. Complete means the
target object and its identified runtime resources are gone. Rejected gives
the reason that the worker could not perform the requested retirement.
Prepared survives controller restart. Kubernetes finalizers keep resources
pending until their owning service finishes cleanup. The worker retries and
does not remove another controller's finalizers.

## Project API

Set `--enable-retirement`, `--project-policy` and `--audit-dsn-file` on
the API. Bind its Kubernetes service account to the retirement operator Role
in each enabled project namespace. The API can submit and observe the request.
The separate worker owns deletion. Install the [audit schema](lifecycle-audit.md)
and choose retention before enabling this route.

Send `POST /v1/projects/{project}/agents/{agent}/retirements` with the
project operator's bearer token, a canonical UUID in `Idempotency-Key` and a
JSON object containing the exact `uid` and `resourceVersion` from the revision
you intend to remove. A missing grant returns 403. An invalid body or key
returns 400. A stale revision or a key already bound to another target in
this project returns 409. An unavailable initial audit write returns 503 and
prevents submission.

The response includes the request ID header, a machine-readable code and the
operation name for an accepted request. HTTP 202 means the worker is pending.
Repeat the same authenticated request to observe the outcome. HTTP 200 with
`retirement_complete` confirms cleanup. Concurrent retries produce one
Kubernetes request. The API checks current project membership on every retry.

The audit database records the verified principal and the result of each API
attempt. A submitted mutation has a committed received event before Kubernetes
creation. Denied and malformed attempts carry no unverified target UID or
revision. The worker's immutable request and status retain the outcome if the
client disconnects before polling it.
