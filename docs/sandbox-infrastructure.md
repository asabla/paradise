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
