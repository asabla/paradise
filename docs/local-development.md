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
This login belongs to the disposable realm. Project assignments are configured separately in [Project access](project-access.md).

`./scripts/local down` removes this checkout's cluster, registry and local
login files. Local Docker image caches may remain. Cluster state and identity
data are disposable. The platform API, operator and framework adapters have
their own implementation issues.

## Failure and recovery tests

Run `./scripts/test-recovery` with the bootstrap prerequisites. It copies the
tracked source files into a temporary directory, creates a fresh cluster with
its own identity provider and removes it after the run. The suite checks
concurrent duplicate requests against the API server, restores a known
ConfigMap checkpoint after mutation and deletion, replaces the workload Pod,
and observes OIDC discovery before, during and after a provider outage. Fixture
timestamps are deterministic. Real service waits have explicit deadlines.

The script prints the diagnostics directory. Set `PARADISE_LOG_DIR` to an
existing directory to select its parent. CI retains failure logs. The scope
of the restore check is the Kubernetes fixture. Database migrations, object
storage and production recovery objectives have separate acceptance criteria.

With the checkout cluster running, execute `./scripts/test-postgres-restore` to
test PostgreSQL backup and recovery. The suite seeds two revisions with binary
payloads, takes a logical archive, replaces the source Pod and restores the
archive to an independently initialized server. It checks row contents and
ownership after restore. Both servers listen on Unix sockets in a temporary
namespace. The suite removes its volumes and archive on exit. The fixture
schema is internal to the test. Framework state compatibility is tracked in #45.

## Authenticated identity

With the realm forwarded on port 9080, start the API in a separate terminal:

```sh
go run ./cmd/paradise-api \
  --issuer http://localhost:9080/realms/paradise-local \
  --audience paradise-api
```

The seeded public client `paradise-local-cli` issues development access tokens
for `paradise-api`. Send one as an HTTP Bearer token to
`http://127.0.0.1:3100/v1/identity`. This endpoint returns the verified issuer
and subject. The realm signs tokens with RS256; an expired token, another
audience, or an ID token receives HTTP 401. Configure HTTPS for non-loopback
issuers. Development realm changes roll the disposable identity Pod on the
next bootstrap, which starts a fresh development login session.

For project reads, configure [Project access](project-access.md).

[Run the synthetic observability stack](local-observability.md)

## Workload network policy

Run `./scripts/test-network-policy` on the checkout cluster. It sends HTTP
health requests between a rendered workload and a fixture in another temporary
namespace. It checks ingress and egress with the workload's default policy,
with a port-specific rule for that peer, and after revocation. These requests
use Pod IPs so DNS availability cannot account for a denied connection.

[Create and debug framework starter projects](developer-starters.md).

The upstream compatibility suite builds a kind node from the Kubernetes v1.37.4 server release archive, verifies the running server and client versions, and exercises CRD admission, controller rollout, Pod replacement and Agent suspension and resume. Run `scripts/test-upstream-kubernetes OUTPUT_DIRECTORY` with Docker, kind v0.33.0, kubectl v1.37.4 and a new or empty evidence directory. The K3s development cluster uses the separate version pinned by `scripts/local`.
