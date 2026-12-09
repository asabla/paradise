# Developer and operator quickstarts

Start from the root of a Paradise checkout. The developer exercise edits and tests an application locally. The operator exercise installs the control plane in a disposable cluster and verifies an upgrade with an active session.

## Developer

Install Bash, Git, jq, curl and the Go version in `.go-version`. Set `work` to a new directory. The custom Go starter can run entirely offline after the CLI and its Go dependencies are available.

```sh
work=$(mktemp -d)
go build -mod=readonly -o "$work/paradise" ./cmd/paradise
"$work/paradise" init --name forecast --framework custom "$work/forecast"
(cd "$work/forecast" && GOPROXY=off go test ./...)
```

Change the application name returned by the health endpoint, test it and start it locally. These commands run in the same shell.

```sh
sed -i 's/"runtime": "reference"/"runtime": "forecast"/' "$work/forecast/main.go"
(cd "$work/forecast" && GOPROXY=off go test ./... && GOPROXY=off go build -buildvcs=false -o "$work/forecast-app" .)
PORT=18991 "$work/forecast-app" >"$work/forecast.log" 2>&1 &
forecast_pid=$!
curl --retry 8 --retry-connrefused -fsS http://127.0.0.1:18991/healthz | jq -e '.runtime=="forecast" and .status=="ok"'
curl -fsS http://127.0.0.1:18991/runtime/v1/capabilities | jq -e '.protocolVersion=="paradise.runtime/v1" and .profiles==[]'
kill "$forecast_pid"
wait "$forecast_pid" || true
```

The custom application advertises health and discovery. To run an agent turn, initialize a framework starter such as CrewAI and run its packaged runtime test with the local stack. The framework guide identifies the editable source, lockfile, model setting and debugging command for each profile. The signed deployment guide covers publishing a real digest and verifying it before first submission. [Framework starters](developer-starters.md) · [CLI contexts and run events](developer-cli.md) · [Signed deployment](source-deployments.md)

A fresh `agent.json` contains an empty image until the build is published. Validation reports that missing digest. A 401 from the API calls for a valid token with the configured issuer and audience. For a 403, check the selected project and the authenticated subject's grant. A stale update must read the current UID and resource version before it retries.

## Operator

Use a disposable Ubuntu 24.04 x86-64 machine with a local Docker Engine capable of running K3s, a C compiler, Bash, Git, curl, jq, OpenSSL and flock. Install the pinned Go version, k3d v5.9.0, kubectl v1.37.3 and Helm v4.3.3. The first run downloads pinned images and build dependencies. The checkout's private development realm supplies the test identities.

```sh
./scripts/local up
./scripts/local status
export KUBECONFIG="$PWD/.paradise-local/kubeconfig"
kubectl get --raw=/readyz
kubectl -n paradise-local rollout status deployment/document-assistant --timeout=2m
./scripts/test-helm-install
./scripts/local down
```

The Helm exercise creates a project namespace, issuer and TLS configuration, installs an earlier control plane, upgrades it, checks the same session during a provider outage and restores service before rolling back. It uninstalls the chart and checks that project resources survive. `local down` removes the disposable cluster owned by this checkout. For a persistent site, supply a verified control-plane digest, an enforcing network plugin, your issuer, project assignments, TLS materials and organization-specific retention and backup settings. [Installation](helm-install.md) · [Project permissions](project-access.md) · [Backups](project-backups.md)

If the cluster fails to start, verify that Docker can run a K3s node and that the pinned tools are on PATH. If an Agent stays pending, inspect its status conditions, deployment events and image digest. A model call needs an explicitly configured project model and budget. The self-hosted model path uses local vLLM. A Claude deployment additionally needs a site-approved licensed endpoint. [Architecture and component ownership](architecture.md) · [Local inference](local-inference.md) · [Claude provider requirements](claude-worker.md)
