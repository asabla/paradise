# Kubernetes sandbox infrastructure

The OpenShell Kubernetes compute driver consumes the namespaced
`agents.x-k8s.io/v1beta1` Sandbox API. The checkout-cluster fixture installs
Kubernetes SIG Agent Sandbox v1.0.13. Its release bundle is pinned by SHA-256,
and the Linux amd64 controller and test image are mirrored into the checkout
registry. Cluster-scoped CRDs and controller RBAC are administrator operations.

Run `./scripts/test-agent-sandbox` after `./scripts/local up`. It waits for the
CRD and controller, creates a restricted tokenless workload in a disposable
default-deny namespace, verifies Pod ownership, suspends the Sandbox and waits
for the Pod to disappear before deleting the Sandbox. The controller stays
installed for the lifetime of the checkout cluster.

[Agent Sandbox release](https://github.com/kubernetes-sigs/agent-sandbox/releases/tag/v1.0.13)

## Install the controller in an existing cluster

Use an administrator context. The release bundle creates cluster-wide RBAC and
the Sandbox CRD and installs the controller in `agent-sandbox-system`. Mirror
the pinned v1.0.13 controller image from `scripts/test-agent-sandbox` into an
approved registry and record its destination digest. The tested platform is
Linux amd64. Download the matching upstream manifest and run the installer.

```sh
curl -fLO https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.13/sandbox.yaml
./scripts/install-agent-sandbox "$KUBE_CONTEXT" ./sandbox.yaml "$CONTROLLER_IMAGE"
```

The installer verifies the release bundle checksum before applying it, waits
for the CRD and controller rollout, and checks the live image against the
supplied digest. Use the same context to install the gateway.

## OpenShell gateway

`./scripts/test-openshell-gateway` adds OpenShell 0.1.12 to the checkout
cluster after the Agent Sandbox check. It verifies the upstream Helm package
checksum, mirrors the pinned Linux amd64 gateway, trusted sandbox runtime
and supervisor, and configures the native Kubernetes driver for
operator-provisioned workspaces. The gateway runs in its own infrastructure
namespace with a ClusterIP service, TLS and client certificates. The PostgreSQL
login owns only its dedicated database. The test checks readiness, the native
migration and the server certificate over a loopback port-forward.

The TLS keys and database credential are generated for the disposable
environment and removed with it. Application workloads receive neither.
The gateway installation creates no user memberships or provider credentials.
Tenants need a separately authorized lifecycle service and a provisioned
sandbox workspace before using the gateway.

[OpenShell release](https://github.com/ai-openshell/openshell/releases/tag/v0.1.12)

The lifecycle suite adds a temporary sandbox workspace in a restricted
namespace. The workspace chart grants the gateway its namespaced role. The
test overlays a one-hour operator certificate on the disposable gateway and
uses a private CLI config directory. It submits a pinned image that sleeps,
reads the live Sandbox, stops it and verifies that deletion leaves the
operator-owned workspace namespace intact. The workload receives no projected
Kubernetes token. The trusted supervisor can contact the gateway and cluster
DNS. The test removes its private credentials on exit.

## Install a gateway in an existing namespace

The administrator provisions the Agent Sandbox CRD and controller, a
CNI enforcing NetworkPolicy, an infrastructure namespace and a PostgreSQL
database owned by the gateway login. Supply the connection URI through the
`uri` key of the namespace's `openshell-postgres` Secret. Configure verified
TLS for the database connection and restrict ingress to the gateway. The
validated fixture uses `sslmode=verify-full&sslrootcert=/run/database-ca/ca.crt`
in the URI. The site values mount only the public database CA into the
gateway. PostgreSQL requires TLS for TCP logins. Its certificate must cover
the exact hostname in the URI. The native gateway suite inspects PostgreSQL's
live sessions and checks rejection of plaintext and a mismatched hostname. The
upstream chart provisions gateway TLS material. A site using cert-manager
must install its controller and CRDs before enabling it in the site values.

Mirror the four images identified in `scripts/test-openshell-gateway`.
Record the digest returned by each destination registry. The workload image
is the operator-approved default for that installation. For example, with
each shell variable holding its full mirrored `repository@sha256:…` reference:

```sh
jq -n --arg gateway "$GATEWAY_IMAGE" --arg runtime "$RUNTIME_IMAGE" \
  --arg supervisor "$SUPERVISOR_IMAGE" --arg workload "$WORKLOAD_IMAGE" \
  '{gateway:$gateway,runtime:$runtime,supervisor:$supervisor,workload:$workload}' > images.json
helm pull oci://quay.io/ai-openshell/charts/openshell --version 0.1.12
./scripts/install-openshell-gateway "$KUBE_CONTEXT" "$GATEWAY_NAMESPACE" \
  ./openshell-0.1.12.tgz images.json
kubectl --context "$KUBE_CONTEXT" -n "$GATEWAY_NAMESPACE" rollout status deployment/openshell
```

The installer verifies the chart archive checksum and all four digest references
before calling Helm. It leaves the `openshell` release running. The optional
fifth argument is an administrator-owned Helm values file for site settings
such as the certificate issuer. The checked-in gateway settings retain mTLS,
operator-provisioned workspaces and the ClusterIP service. Provision approved
workspaces separately with the matching workspace chart and namespaced RBAC.

### Project workspace worker

Run one worker configuration per project with a dedicated OpenShell mTLS profile, an operator-approved digest-pinned workload image and an explicit lifetime. Label its native workspace namespace `agents.paradise.dev/openshell-project=<project>`. In the project request namespace bind the worker account to `config/workspace/worker-role.yaml`. Grant that account Kubernetes `get` on the single native Namespace by resource name. Only the trusted worker receives the native profile.

```sh
paradise-sandbox-worker --project alpha --project-policy /etc/paradise/projects.json \
  --issuer https://identity.example/realms/paradise --openshell /usr/local/bin/openshell \
  --gateway internal --workspace alpha-work --image "$APPROVED_IMAGE_DIGEST" --max-lifetime 1h
```

The worker locates the native sandbox by request UID, records its native ID and serializes changes through a namespaced Lease. A restarted worker resumes reconciliation. A recorded sandbox that disappears reports `Missing` and requires an operator decision. Retirement stops compute, retains the native workspace and PVC, and leaves an immutable request tombstone. Only the infrastructure operator controls subsequent data disposal. The lifetime is measured from request creation, including time spent stopped.

### Recover workspace files

OpenShell mounts a ReadWriteOnce PVC at `/sandbox` in the workload. Files that must survive a stop belong under this path. The PVC lives in the project's native workspace namespace and its controlling owner is the upstream Kubernetes Sandbox. A resume starts the image command in a new Pod and remounts the same claim. Process memory, open connections and files outside the mounted root have no restart guarantee.

The operator configures a storage class and namespace ResourceQuota for PVC count and requested capacity. Size these for the site's retention policy, including stopped and retired workspaces. When capacity is exhausted Kubernetes rejects the additional claim. A project retirement keeps the stopped native record and claim. An infrastructure operator deleting the native Sandbox or its namespace can delete its PVC, subject to the storage class reclaim policy. Volume loss and site recovery require a separately tested storage backup. The checkout-cluster fixture covers Pod, worker and gateway restarts.
