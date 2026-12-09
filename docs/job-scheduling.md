# One-shot Kubernetes Jobs

A batch image's entrypoint performs one invocation and exits. Choose an image
with a tested batch entrypoint. A service that listens for HTTP requests keeps
running until its deadline.

In a provisioned project namespace, the administrator installs the batch
workload's default-deny network policy and tokenless service account:

```sh
kubectl -n "${PROJECT_NAMESPACE:?}" apply -f config/job/namespace.yaml
```

With a validated Agent manifest naming the batch image, render one Job with an
explicit invocation name and deadline. This command writes a single Kubernetes
object. Creating it requires Kubernetes permission in the target namespace.

```sh
paradise render-job --namespace "$PROJECT_NAMESPACE" --name forecast-monday \
  --timeout-seconds 120 forecast-batch.json > forecast-monday.json
kubectl create -f forecast-monday.json
kubectl -n "$PROJECT_NAMESPACE" get job forecast-monday
```

The Job snapshots the manifest's image digest and resource limits. It uses
one completion, one active Pod, zero configured retries and the workload's
non-root, read-only container settings. Batch Pods have a separate selector
and receive no Agent Service traffic. The deadline covers the Job's elapsed
active time. Kubernetes records Complete on success and Failed with reason
DeadlineExceeded on timeout. A completed Job retains its status until removed.

An authorized Kubernetes operator can cancel a running Job with
`kubectl -n "$PROJECT_NAMESPACE" delete job forecast-monday --cascade=foreground`.
This removes the Job and its Pods. External checkpoints belong to their state
store and stay available. Kubernetes Job names identify submissions and must
be unique among existing Jobs in the namespace.

Run `./scripts/test-jobs` in the checkout cluster for the completion, timeout
and cancellation cases. The suite builds two local batch images and runs them
under the restricted Pod Security profile. Platform authentication and
framework invocation support are tracked in the project API and runtime issues.

## Session workloads

The project operator can schedule one workload for an allocated session UUID.
Provision a dedicated writable PVC named `session-<uuid>` in the same project
namespace, using storage approved for the project. Give the fixture's workload
UID or group 10001 access to the mount. The operator owns the PVC and binds the
session to its authenticated owner. Workload identities receive no ability to
create Jobs or replace claims. A project workload requires the namespace's
default-deny network policy or the batch and session policy shown above.

```sh
paradise render-session --namespace "$PROJECT_NAMESPACE" --session "$SESSION_ID" \
  --timeout-seconds 3600 session-agent.json > session-job.json
kubectl create -f session-job.json
kubectl -n "$PROJECT_NAMESPACE" get "job/s-$SESSION_ID"
```

The Job snapshots the image and resource limits, exposes the allocated ID as
`PARADISE_SESSION_ID`, and mounts the claim at `PARADISE_CHECKPOINT_DIR`. The
runtime owns its checkpoint format. A second create for the same UUID returns
AlreadyExists. A missing claim leaves the Pod pending. The Job deadline applies
to a pending or active workload.

To stop the workload during operator administration, delete its Job with
foreground propagation and wait for its Pods to terminate. The Job has no
owner reference on the checkpoint PVC. To resume, submit the compatible image
with the same session ID after the old Job has gone. The cluster suite reads
the original bytes from the same claim in a new Pod. Framework restart
recovery still requires its own compatible checkpoint implementation.
