# Agent reconciliation

The controller watches one explicitly selected namespace. Apply the Agent CRD
once per cluster. In the target namespace install the service account, Role
and RoleBinding from `config/controller/rbac.yaml`. The Role permits observing
Agents, updating their status, and creating and patching their four dependents.
Kubernetes garbage collection removes those dependents after the parent is deleted.

For one-shot batch workloads, see [Job scheduling](job-scheduling.md).

Build the binary for the target Linux architecture with
`CGO_ENABLED=0 GOOS=linux go build -trimpath -o build/paradise-controller ./cmd/paradise-controller`.
Build the image with `docker build -f config/controller/Dockerfile build`, push it to
your registry, and supply its digest when installing the deployment. For example:

```sh
kubectl apply -f config/crd/agents.paradise.dev_agents.yaml
kubectl -n "$NAMESPACE" apply -f config/controller/rbac.yaml
kubectl set image -f config/controller/deployment.yaml --local "controller=$CONTROLLER_IMAGE" -o yaml |
  kubectl -n "$NAMESPACE" apply -f -
```

The controller binds each dependent to the Agent UID. Workload selectors include
that UID. A same-name foreign object produces a Ready=False condition with the
OwnershipConflict reason. Resolve the name conflict before the workload can
become ready. Concurrent replicas use the live UID and resourceVersion before
applying changes. Conflicts trigger another observation with bounded backoff.

## Stop and resume a service

A cluster operator can stop a service by setting `spec.suspended` on its
Agent. The default is false for existing manifests. The Agent retains its
configured replica count, its UID and its owned Kubernetes resources.

```sh
kubectl -n "$PROJECT_NAMESPACE" patch agent/forecast --type=merge \
  -p '{"spec":{"suspended":true}}'
kubectl -n "$PROJECT_NAMESPACE" wait agent/forecast \
  --for='jsonpath={.status.conditions[?(@.type=="Ready")].reason}=Suspended' --timeout=2m
```

The controller sets Deployment replicas to zero and reports Ready=False for
the observed Agent generation, with reason Suspending while scale-down is in
progress and Suspended once the Deployment reports zero replicas. It clears
runtime capabilities while stopped. The operation retains external checkpoint
data. Process memory ends with the Pods. Setting `spec.suspended` to false
restores the configured replica count and waits for normal readiness.

## Rollout status

Read Ready and supportedCapabilities only when status.observedGeneration equals
metadata.generation. Ready requires the deployment controller to have observed
the current workload generation and all requested replicas to be updated, ready
and available. The sole reported capability is the existing runtime health probe.
A watched change to a dependent triggers reconciliation. Periodic checks also
recover from missed events.

Run `./scripts/test-controller` after `./scripts/local up` for the real-cluster
suite. It creates a private test namespace and uses the checkout's local registry.

## Project Agent quota

Set the maximum number of Agent definitions in a project's provisioned
namespace with Kubernetes ResourceQuota. Choose the limit for that project
and apply it using an administrator identity.

```sh
kubectl --namespace "${PROJECT_NAMESPACE:?}" create quota paradise-agents \
  --hard="count/agents.agents.paradise.dev=${MAX_AGENTS:?}" \
  --dry-run=client -o yaml | kubectl --namespace "$PROJECT_NAMESPACE" apply -f -
kubectl --namespace "$PROJECT_NAMESPACE" describe quota paradise-agents
```

Check the hard and used counts before opening the namespace for submissions.
The API server enforces the limit across clients. A denied create returns
HTTP 403 and leaves no Agent for the controller to reconcile. Deleting an
Agent releases a slot once quota accounting observes the deletion.
A quota on the number of Agent definitions counts each definition once,
regardless of its replica count. Pod, CPU, memory and Job limits are separate
Kubernetes quota resources.

The real-cluster suite in `./scripts/test-agent-api` submits two Agents
concurrently with one slot available, verifies the names stored in the
namespace and retries the denied request after releasing the slot.
