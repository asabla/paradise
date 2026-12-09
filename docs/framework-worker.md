# Framework worker socket

The Go runtime host can delegate application code to a framework container in the same Pod. Mount a private shared volume in the two containers and pass `--framework-socket /run/paradise/worker.sock --framework-timeout 5m` to the host. The worker needs only the socket, its own framework files and its explicitly configured application resources. The host verifies identity, enforces project access, owns the run and its event cursor, and keeps session results in process memory.

Each invocation opens its own Unix stream. Messages are newline-delimited UTF-8 JSON. The first message from the host contains `version` set to `paradise.framework/v1`, `input`, and optionally the previous completed session result in `previous`. Tokens, project grants and Kubernetes credentials stay outside the protocol.

| Framework message | Host behavior |
| --- | --- |
| `{"type":"output","data":"hello"}` | Adds a replayable output event. |
| `{"type":"approval"}` | Pauses, waits for an authorized decision, and replies with a boolean `allow`. Denial fails the run. |
| `{"type":"result","data":{"value":"hello"}}` | Completes with this JSON result. |
| `{"type":"failed"}` | Fails the invocation without returning framework diagnostics. |

A disconnected worker, missing result, unsupported message, exceeded deadline or exceeded output bound fails the run. The bounds are 64 KiB per message, 1,024 messages and 2 MiB per invocation. Cancellation closes the connection and the host records the terminal event. A worker performing asynchronous work must watch for disconnection and cancel its own task. A Pod replacement clears this runtime's run and session history.

## CrewAI and LlamaIndex examples

The examples package CrewAI Flow 1.15.51 and LlamaIndex Workflows 2.26.1 separately. Each uses its native workflow engine for an offline string task and the same authenticated Go host as the custom reference. The shipped OCI entry point starts both processes and shuts down the remaining process when either exits. Use the same issuer, audience, project policy, listener and capacity arguments as the reference runtime. Supply writable private temporary storage at `/tmp` and run the image as uid 10001 in a tokenless workload.

Build from the repository root on Linux amd64. Set `FRAMEWORK` to `crewai` or `llamaindex`.

```sh
build=$(mktemp -d)
cp -R examples/framework-workers/. "$build/"
CGO_ENABLED=0 go build -trimpath -o "$build/paradise-runtime" ./cmd/paradise-reference-runtime
docker build --build-arg FRAMEWORK="$FRAMEWORK" -t "$FRAMEWORK-worker:local" "$build"
```

Record the pushed digest and declare the profiles in `examples/framework-workers/capabilities.json`. Both examples support host-scoped service, job and process-local session runs, approval, cancellation and event replay. They use no model, external tools or cloud account. The examples exercise CrewAI Flows and LlamaIndex Workflows specifically. Install only the dependencies of the selected framework.
