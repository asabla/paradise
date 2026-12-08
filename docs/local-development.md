# Disposable local Kubernetes

Use Linux with a local Docker Engine, a C compiler, Bash, util-linux (flock),
jq, the Go version in `.go-version`, k3d v5.9.0 and kubectl v1.37.3.
The integration workflow exercises Ubuntu 24.04 on x86-64. The Docker host
must support running a K3s node. Allow pulls from Docker Hub, GHCR and Quay.

Run `./scripts/local up` from the checkout. It starts Kubernetes v1.37.3
(K3s), CoreDNS, a loopback-published image registry and a development-only
Keycloak realm. It builds the repository's HTTP health fixture, pushes it
to the local registry and deploys the digest with the Paradise renderer.
Repeat the command to reconcile the same checkout. Check readiness with
`./scripts/local status`. Each checkout has a private kubeconfig.

```sh
export KUBECONFIG="$PWD/.paradise-local/kubeconfig"
kubectl -n paradise-local port-forward deploy/identity 9080:8080
```

Open `http://localhost:9080/realms/paradise-local/account/` and sign in as
`developer` using the checkout-specific password in `.paradise-local/password`.
This login belongs to the disposable realm. Platform role mapping is owned by #22.

`./scripts/local down` removes this checkout's cluster, registry and local
login files. Local Docker image caches may remain. Cluster state and identity
data are disposable. The platform API, operator and framework adapters have
their own implementation issues.
