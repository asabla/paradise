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
