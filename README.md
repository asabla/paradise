# Paradise

Paradise is a Kubernetes-native platform for developing, deploying, evaluating and operating AI agents on infrastructure you control.

## Development status

The v0.5 milestone is in development. On a disposable Kubernetes cluster you can
submit a namespaced Agent, observe its rollout and read its definition or status
through the authenticated project API. The CLI renders manifests locally.
Framework profiles describe packaging targets; adapter support is tracked in
the [v0.5 milestone](https://github.com/asabla/paradise/milestone/1).

- [Start a local cluster and sign in](docs/local-development.md)
- [Install the Agent controller and inspect rollout conditions](docs/controller.md)
- [Configure project roles](docs/project-access.md) and [query the API](docs/project-api.md)
- [Trace a synthetic execution through the observability stack](docs/local-observability.md)

## Get started

Follow the [developer and operator quickstarts](docs/quickstarts.md) to edit and run a starter offline or install the control plane in a disposable cluster. Use the Go version in `.go-version` when building the CLI and the Kubernetes components.

```sh
go test ./...
go vet ./...
go run ./cmd/paradise frameworks
go run ./cmd/paradise validate examples/document-assistant.json
go run ./cmd/paradise render --namespace tenant-demo examples/document-assistant.json > rendered.json
```

Build the CLI with `go build -o bin/paradise ./cmd/paradise`.

The example uses a placeholder image reference. The rendered Kubernetes List contains a ServiceAccount, NetworkPolicy, Deployment and internal Service. Review the output; it is not an operational agent deployment as supplied.

The reference HTTP runtime in `examples/reference-agent/` provides a health endpoint. Run it locally with `go run ./examples/reference-agent`, or package its Dockerfile in your own trusted build environment. It is only a health-check fixture, not an AI agent.

Paradise uses an explicitly selected namespace, digest-pinned images, bounded resources, non-root containers, read-only root filesystems, and network-deny defaults. The operator must provision namespaces, admission policies and authorized connectivity before using the rendered resources. The network policy requires a CNI that enforces NetworkPolicy; other applicable policies can grant access. These defaults do not constitute complete tenant isolation.

## Contributor checks

Install the Go and Node.js versions in `.go-version` and `.node-version`, Git,
Bash, a C compiler for the race detector, and the Chromium system libraries
listed by Playwright. From the repository root run `./scripts/check`. CI uses
the same command on Ubuntu 24.04. The first run downloads pinned check tools,
browser binaries and Kubernetes schemas. Coverage is printed by function.

Go check tools have their own module under `quality/go`. Browser tests exercise
the production design assets in Chromium with axe. Application manifest checks
validate both the input contract and the rendered Kubernetes objects.

## Architecture

- [Architecture and implementation roadmap](docs/architecture.md)
- [Deployment contract](docs/deployment-contract.md)

The existing MIT license applies.

## Developer portal

Run `go run ./cmd/paradise-portal` and open `http://127.0.0.1:3000`.
Browse and filter the CLI's actual framework profiles or read the local
deployment contract. The portal serves these public reference views from
embedded assets. Operational views depend on the platform API.
