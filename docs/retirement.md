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
