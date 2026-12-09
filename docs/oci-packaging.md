# OCI worker packaging

A worker release names an immutable OCI digest and a v1 capability declaration.
The static packager accepts a self-contained Linux amd64 or arm64 executable
and an expected runtime discovery document. It generates an OCI layout tagged
`worker` with a read-only-compatible entrypoint, UID/GID 10001, the declared
protocol and profiles, and a reproducible manifest digest.

```sh
./scripts/build-go-worker "$KUBE_CONTEXT" examples/reference-agent ./reference-worker
go run ./cmd/paradise-package --binary ./reference-worker \
  --capabilities examples/reference-agent/capabilities.json --output ./worker-layout
oras cp --from-oci-layout ./worker-layout:worker "$REGISTRY_REPOSITORY:candidate"
```

The standard-library Go builder accepts a flat set of Go files and embedded
JSON. It mounts them read-only in a fresh restricted namespace. The pinned
compiler has bounded CPU, memory, temporary storage and runtime. It receives
no network egress, Kubernetes token, container daemon socket or signing keys.
Only the resulting executable is collected through the read-only output mount.
Use a cluster with an enforcing CNI. Perform registry publication and signing
outside the build namespace. Other toolchains may supply their own signed
OCI image with the same runtime contract.

| Runtime profile | Evidence required before advertising support |
| --- | --- |
| Service | Healthy and ready HTTP endpoints, exact discovery declaration and invocation conformance for supported features. |
| Job | Bounded deadline and cancellation, terminal result and persisted output when declared. |
| Session | Ownership, ordered replay, stop and the declared persistence and restart behavior. |

The minimal probe advertises no invocation profiles. The packaged reference
host exercises service, job and session operations with process-local state.
OpenShell lifecycle and persistent checkpoint fixtures separately verify the
sandbox and storage boundaries. Adapter authors must supply their own
conformance results for durable restart or additional profiles.

The artifact integration suite builds the probe in Kubernetes, packages the
same binary twice, publishes the OCI manifest, and signs the image and bound
provenance outside the worker. After admission the cluster runs the approved
digest and checks its discovery document. A declaration claiming an unsupported
service profile fails the check. For existing adapters, run
`go run ./quality/runtime-discovery --url "$RUNTIME" --expect capabilities.json`
and the invocation suite for each declared profile before promotion.
