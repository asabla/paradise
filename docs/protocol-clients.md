# Invoke an Agent through A2A or AG-UI

An operator enables these interfaces on a single Agent runtime with `--client-project alpha --client-agent forecast --client-origin https://forecast.example.test`. Route that HTTPS origin to the host that owns the Agent. The Agent card uses the configured origin. The public card contains the text skill, protocol version, transport and bearer scheme. Runtime credentials come from the deployment’s OIDC login. Supply a short-lived token with the runtime audience for each private request.

| Client | Supported operations | Scope and limits |
| --- | --- | --- |
| A2A 1.0 HTTP+JSON | Discover at `/.well-known/agent-card.json`, send, stream, get, cancel and subscribe under `/a2a`. Set `A2A-Version: 1.0`. | One user text part per message. The server creates the task and context. Send another message with the returned context ID to continue an authorized session. The response contains a text artifact when a turn succeeds. |
| AG-UI 1.0 | POST one user text message to `/ag-ui` and consume SSE run and text-message events. | Each call starts a service run. Client thread and run IDs label the UI. The server returns the authoritative run ID in `X-Paradise-Run-ID`. The text event contains the completed reply. |
| Paradise runtime v1 | Submit service, session or Job runs, read state, replay numbered events, decide approvals and cancel. | The runtime discovery document reports the persistence and recovery capabilities of the installed host. |
| Project OpenAPI | Read project Agents, rollout conditions, release records and revision history. | Use the separately configured project API and its audience. The published contract is in `api/http`. |

A2A reads require project execution access and task ownership. Cancel through the A2A interface as an owner with stop permission. The native runtime also allows a designated project operator to stop a run. Approval decisions use the audited runtime endpoint. Reading or reusing another identity’s task or context returns 404.

Streams last at most 15 seconds per connection and end by token expiry. Recover an interrupted A2A stream with GetTask and subscribe for live state, or use the native numbered event cursor for replay. Reconnect to native run status after an interrupted AG-UI stream. Disconnecting a client leaves the authorized run in its current state. Repeating a send starts a new turn. Clients should retain the returned task ID when available.

Push notifications, agent-selected callbacks, file parts, client-defined tools, state patches, client-supplied history, JSON-RPC and gRPC are outside this text profile. Submit tool operations separately through the approved tool service. The AG-UI service rejects nonempty tools, context, forwarded properties and state.

The Kubernetes runtime matrix runs the upstream A2A JavaScript client against each packaged framework and checks AG-UI events against the pinned upstream schemas. The test includes foreign-owner reads, role rejection, task cancellation, unsupported versions, message contents and the terminal state.
