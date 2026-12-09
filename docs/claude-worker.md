# Claude Agent SDK

Build the worker image from `examples/framework-workers/claude` with the locked Anthropic Agent SDK 0.3.337. The Linux amd64 package installs the official Claude Code executable. The operator must have rights to install this software and use the configured commercial model. Review the [upstream terms](https://code.claude.com/docs/en/legal-and-compliance) before building or distributing an image.

Deploy the private worker beside the [Go runtime host](framework-worker.md). Mount a shared socket directory at `/tmp/paradise-framework`, writable private temporary storage, and an owner-only persistent directory for native sessions. The runtime identity and project checkpoint credentials belong to the host. Only the worker needs the approved provider credential. Limit worker egress to the approved gateway. The gateway must implement the Anthropic Messages API and enforce site policy and spending limits.

| Worker setting | Example |
| --- | --- |
| `PARADISE_CLAUDE_ORIGIN` | `https://claude.alpha.svc` |
| `PARADISE_CLAUDE_CA` | `/trust/ca.crt` |
| `PARADISE_CLAUDE_KEY_FILE` | `/provider/key` (read-only regular file) |
| `PARADISE_CLAUDE_MODEL` | Site-approved Claude model ID |
| `PARADISE_CLAUDE_MAX_USD` | `0.25` per SDK turn |
| `PARADISE_CLAUDE_STATE` | `/state/claude` owned by UID 10001, mode 0700 |
| `PARADISE_CLAUDE_DOCUMENT` | Optional fixed, read-only regular file up to 64 KiB |

Missing configuration prevents startup. A provider refusal fails the run. The worker sends user text, the native conversation history and authorized tool results to the configured provider. The optional document operation returns a SHA-256 digest after the host obtains approval. The worker registers no general file, command, browser or network tool.

Native streaming goes to the host event stream. Cancellation closes the SDK query. A successful turn publishes an immutable transcript revision and returns its identifier to the host. A restarted worker can resume when the authenticated host supplies its last completed revision and the private store is mounted at the same absolute path. Protect and back up the transcript volume and host checkpoint database together. Apply the project's retention policy to both. In-flight events and pending decisions expire on host replacement.

Run `./scripts/test-claude-worker` in the disposable cluster. This test uses the real SDK subprocess, an offline Messages transport, isolated processes, and synthetic documents. It covers streaming, owner-controlled approval, denial, cancellation, failed provider responses and native session restoration. It does not evaluate a hosted Claude model. A site with a licensed endpoint can independently run the two-turn qualification in `integration/runtime/claude/provider.mjs` after installing the locked worker dependencies with `npm ci` in its directory and setting the table's variables. The site supplies the credential and pays the provider for those turns.

Use `paradise init --framework claude-agent-sdk --name forecast ./forecast` for an editable worker with its locked dependencies. `docker build -t forecast:dev ./forecast` builds the private worker. The generated `deployment.yaml` runs the trusted HTTP host and SDK worker in separate containers. Supply the signed worker digest with `--image` and the compatible Paradise runtime host digest with `--host-image`, or fill the empty image fields after publication. The conformance suite builds and runs the generated worker and checks the deployment with Kubernetes server-side validation.

Provision the named project policy, host configuration, model configuration, gateway and database CA ConfigMaps, restricted provider, checkpoint and approval Secrets, and a project-owned transcript PVC before applying the deployment. The host Secret connections must match the named project and immutable release. Use verified TLS with the mounted database CA. Run in a restricted project namespace with approved identity, database and model gateway egress. Expose port 8081 through the site's authenticated ingress. The model setting and provider credential come from the licensed site.

The worker emits one content-free workload log per native turn and document operation. Completed turns report the input and output token counts returned by the SDK. Durations include approval waits. The host supplies the authoritative project and run identity.
