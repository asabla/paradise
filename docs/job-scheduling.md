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
