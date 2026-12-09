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

## Pydantic AI and Vercel AI SDK

The Python Pydantic AI 2.80.0 example uses a FunctionModel bound to the project gateway and a typed output function. The TypeScript example uses AI SDK 7.1.3, the OpenAI-compatible provider and a strict Zod schema. Both accept one text input and require a JSON object with one string field named `value`. A malformed response, disconnect or denied gateway request fails the run. The Python and TypeScript workers cancel the in-flight provider operation when the host closes the private socket. Output events follow successful validation. Run history and session memory live in the host process.

Configure `PARADISE_MODEL_GATEWAY` with the project URL ending in `/v1/projects/<project>/model/v1`, `PARADISE_MODEL` with its approved model name, and `PARADISE_MODEL_TOKEN_FILE` with a read-only, rotating credential for that project. The samples read the current token on each invocation. Use the project's TLS Kubernetes Service DNS name. Loopback HTTP is supported for a colocated gateway. Supply private CA trust with `PARADISE_MODEL_CA` for Python or `NODE_EXTRA_CA_CERTS` at process startup for Node. These examples configure one provider, keep automatic tracing off, and register no framework tools.

Use the Pydantic build argument and Vercel Dockerfile from `integration/runtime/framework-pod`. CI runs the two actual SDKs through the Go host, Keycloak and the real budget-enforcing gateway. A deterministic loopback model supplies valid, malformed, delayed and disconnected responses. The independent local inference suite exercises the same gateway with the in-cluster vLLM model.

## OpenAI Agents SDK

The Python and TypeScript templates use the SDK Runner and an explicitly configured Chat Completions model pointed at the project gateway. The tested SDK versions are Python 0.27.0 and TypeScript 0.23.2. The worker passes no provider tools, disables tracing before constructing the Runner, and requests one turn. The host exposes ordered run events, gates execution on a designated approval when requested, and closes the worker connection on cancellation. Model or role revocation fails the run. Configure the three `PARADISE_MODEL` settings as for the other code-first workers.

For a session turn the trusted host supplies the previous successful reply from that owner's session. The Python worker seeds a private SQLite SDK session in memory. TypeScript seeds a MemorySession. The model receives this reply as an assistant message before the new user input. This one-turn history bounds stored conversation data. With the default process profile, replacing the host expires the session and its event stream. No external thread IDs or hosted session APIs are used.

Run `./scripts/test-runtime-pod openai-python` and `./scripts/test-runtime-pod openai-typescript` to exercise the packaged applications. The history test requires the gateway to receive the previous reply in the SDK's assistant-message history. The tests also exercise model disconnects, invalid results, cancellation and authorization with a local Keycloak realm.

### Isolated host and durable SDK sessions

For OpenAI SDK sessions, run the operator-built Go host and the framework as separate containers. Give the host the project checkpoint connection and CA, project policy, immutable release UID and the worker socket. Give the framework its application files, scoped model token and the socket mounted at `/tmp/paradise-framework`. Launch the worker with `python /app/worker.py` or `node /app/node-host.ts --worker-only`. Use a private shared emptyDir and group permissions allowing only those containers to open the socket. Keep the database writer and project policy out of the worker's mounts.

The supported durable mode restores the last completed structured result to the verified owner on the same release. The SDK receives that result as its previous assistant turn. Run handles, pending approvals and event history remain process-local. The cluster fixture replaces the entire Pod, obtains fresh Keycloak credentials and requires the real SDK to send the recovered assistant turn to the configured gateway.

## LangGraph and Deep Agents

The LangGraph 1.3.0 starter chooses a direct or reviewed branch. Its reviewed node calls the native interrupt API. The socket host pauses the run and sends the verified decision back before the graph can issue a native resume command. A denied decision or closed connection terminates the invocation. The packaged offline starter uses a fresh memory checkpointer per invocation. The project-scoped PostgreSQL conformance test runs the same graph with the native saver, stops after the interrupt, and resumes from a separate process after database restart and archive restore. The process-local runtime cannot recover an outstanding approval handle after Pod replacement.

Deep Agents 0.7.47 reads one invocation-local JSON document using its native read_file tool and StateBackend. Its bundled deterministic model issues only that fixed read operation. Each invocation starts with a new virtual filesystem. The example exercises the native agent loop without external inference, credentials, subprocesses or host filesystem access. OpenShell workspace persistence is a separate execution profile. Both Python images disable LangSmith export and run under the same default-deny Pod network policy as the offline workflows. Install the pinned wheels from each starter's hashed requirements. Both framework packages use the MIT license. Neither starter requires the LangSmith hosting service.

The LangGraph session profile can persist completed graph turns with the same trusted-host PostgreSQL settings used by the OpenAI SDK sessions. On reconnect, the host supplies the stored result from the authenticated owner's session and release. The worker restores the declared result and turn-count channels into the graph, then runs the new input through the direct or approval branch. A previous approval never authorizes a new turn. Run `scripts/test-runtime-pod langgraph` to continue a session after replacing both containers.
