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
