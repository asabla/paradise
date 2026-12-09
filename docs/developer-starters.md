# Create and debug a starter

Build `paradise` and the Linux runtime host from the same checkout. The CLI includes the application and dependency locks used by the Kubernetes conformance suite. Initialize a new directory. A second initialization of an existing directory returns an error and preserves local edits.

```sh
go build -o /tmp/paradise ./cmd/paradise
/tmp/paradise init --framework crewai --name forecast ./forecast
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o ./forecast/paradise-runtime ./cmd/paradise-reference-runtime
docker build --build-arg FRAMEWORK=crewai -t forecast:dev ./forecast
```

| Starter | Editable application | Local behavior |
| --- | --- | --- |
| `eve` | `agent/agent.ts`, `agent/channels`, `agent/tools` | Self-hosted native HTTP application with Workflow Postgres. See the [Eve runtime guide](eve-runtime.md). |
| `claude-agent-sdk` | `application.mjs` | Private native worker and authenticated host. Set both immutable image references for the generated Deployment. See the [Claude worker guide](claude-worker.md). |
| `custom` | `main.go` | Standalone Go health and discovery endpoints. Run `go test ./...` in the project, then `go run .`. |
| `crewai`, `llamaindex` | `<framework>/application.py` | Native offline workflows. Use Python 3.12 and the hashed requirements. |
| `pydantic`, `openai-python` | `<framework>/application.py` | Native Python SDKs with an explicitly configured model gateway. |
| `vercel`, `openai-typescript` | `<framework>/application.ts` | Native TypeScript SDKs. Install from the application directory with `npm ci --ignore-scripts`. |

For Python code-first starters pass the Python base selected for these SDKs to Docker as an additional build argument.

```sh
--build-arg PYTHON_BASE=python:3.15-slim-bookworm@sha256:703fe652e2a2e47adbeaad9e7513221004a80f013c7c2e01a5ddccf2854c43cc
```

To debug an offline Python application before packaging, run the following in a fresh virtual environment from the generated directory. Edit the workflow implementation, change the assertion to the expected output and rerun it.

```sh
python -m pip install --require-hashes -r crewai/requirements.txt
(cd crewai && CREWAI_DISABLE_TELEMETRY=true OTEL_SDK_DISABLED=true python -c 'import asyncio, application; assert asyncio.run(application.run("forecast")) == "forecast"')
```

Run `./scripts/local up` and `./scripts/test-runtime-pod crewai` from the Paradise checkout for the generated starter's full cluster test. Choose the corresponding starter name for the other frameworks. The test packages the generated source, starts an authenticated host, checks discovery, invokes the workflow, reads events, cancels a run and replaces the Pod. Model-backed tests run a local deterministic provider behind the authenticated gateway. To repeat the cluster test using your edited application, run `./scripts/test-runtime-pod crewai ./forecast`. The shipped conformance examples return the input string. For debugging a modified container with a different application contract, use the same host arguments and private mounts as the runtime fixture. Set the listener to the declared container port and configure the issuer, audience and project policy. For reviewed deployment use the project's release workflow and a signed immutable image.

After building and publishing an image, put its registry, repository and digest in `agent.json` and run `paradise validate agent.json`. To scaffold from an already published digest, pass `--image` at initialization. A fresh manifest with an empty image fails validation until a digest is supplied.

For a native branching or file-processing example, run `paradise init --framework langgraph` or `--framework deep-agents` with the same name and new-directory arguments. Use `--build-arg PYTHON_BASE=python:3.15.2-slim-trixie@sha256:08a4c22c92b79ec821a7ad49768480039ee5b7accac3955228e75366e30abc8e` for the current orjson binary wheel. Both support `scripts/test-runtime-pod` with edited input. The LangGraph starter uses a native interrupt for reviewed inputs. The Deep Agents starter reads a private, invocation-local file with an offline deterministic model.

## Enterprise Python profiles

Use `--framework google-adk` or `--framework microsoft-python`. The Python 3.15.2 profiles run Google ADK 2.16.0's Runner and Microsoft Agent Framework 1.27.0's Agent, respectively. Each uses a text-only native model client connected to the authenticated project gateway. The host mediates approval, cancellation and ordered output events. The client receives a complete model response per turn. SDK history is reconstructed from the preceding owner-scoped successful turn. Each new run creates its own native SDK context. Set the model, CA, gateway origin and projected token using the model-backed starter deployment.

Use `--framework microsoft-dotnet` for the native C# Agent Framework 1.29.0 starter on .NET 11. The same approval, gateway and owner-scoped prior turn pass through a ChatClientAgent and its project IChatClient. The Go host handles the public runtime protocol. The worker communicates over a private Unix socket. Restore with `dotnet restore --locked-mode` when building locally.

From the developer checkout, `paradise build --framework crewai --tag forecast:dev ./forecast` builds the editable directory using the local Docker daemon. Give Docker a project directory containing only intended build inputs and keep credentials outside the context. For host-backed starters, first place the matching Linux `paradise-runtime` executable in that directory as shown above. Build progress goes to stderr. The JSON receipt contains the local tag and image ID. Publishing and signing produce the registry digest used for deployment.

Use `paradise deploy --dry-run agent.json` to verify the signed image and admission policy, followed by `paradise deploy agent.json` for first submission. For updates, supply the observed UID and resource version from `paradise status AGENT`. Read the owner's ordered run history with `paradise logs --after 0 AGENT RUN_UUID`. This command follows the runtime event stream and its project authorization and replay rules.

### Deploy and update an edited application

The signed starter journey exercises CrewAI, LlamaIndex and Pydantic AI from a fresh directory. Start with `paradise init --framework crewai --name forecast ./forecast`, edit the application, and build the trusted host into the directory as above. Configure the host's issuer, audience, listener, capacity and project policy through the site's reviewed image command. The journey uses the standard revision-bound credential grant to mount a live project policy at `/run/paradise/credential/value` and permit HTTPS access to Keycloak. An operator authorizes that grant for each Agent UID and image digest.

Run `paradise build --framework crewai --tag forecast:dev ./forecast`. Publish the resulting image and its signed build provenance under the project's approved artifact policy. Put the registry digest in `forecast/agent.json`, then run `paradise validate forecast/agent.json`, `paradise deploy --dry-run forecast/agent.json` and `paradise deploy forecast/agent.json` in your configured project context. Use `paradise status forecast` to inspect readiness and the Agent's UID and resource version. With the project's runtime endpoint configured, invoke a turn with `paradise invoke --input input.json forecast`; the input file for these examples contains a string named `value`. Read the result with `paradise run forecast RUN_UUID`.

For an update, edit the application, repeat the build and signing steps and replace the digest. Use `paradise deploy --uid AGENT_UID --resource-version CURRENT_VERSION forecast/agent.json` after checking the current status. The cluster test invokes the updated native application and checks its changed output. Its Pydantic example selects a deterministic local FunctionModel for this exercise. The gateway-backed Pydantic starter runs separately in framework conformance.
