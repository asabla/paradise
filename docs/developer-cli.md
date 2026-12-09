# Use the project and runtime APIs from the CLI

Set `PARADISE_CONFIG` to a private context JSON file. Choose `--context NAME` or set `PARADISE_CONTEXT` to override its current context. Each endpoint has a separately selected access-token file for its configured OIDC audience. Token and optional PEM `caFile` paths are relative to the context file. Supply short-lived tokens through your approved login workflow. The CLI reads the current file on each request.

```json
{
  "currentContext": "development",
  "contexts": {
    "development": {
      "project": "weather",
      "api": {"url": "https://api.example.test", "tokenFile": "project.token"},
      "inspection": {"weather": {"url": "https://traces.example.test", "tokenFile": "inspection.token"}},
      "runtimes": {
        "weather": {
          "forecast": {"url": "https://forecast.example.test", "tokenFile": "runtime.token"}
        }
      }
    }
  }
}
```

Configure a trusted, project-specific route to the authorized release. The CLI uses the selected API for catalog and rollout reads and the explicitly mapped runtime for execution. HTTPS is required for remote endpoints. Literal loopback addresses also support HTTP for local port forwards. Requests do not follow redirects or select a model provider.

```sh
paradise agents --limit 20
paradise status forecast
paradise revisions forecast
paradise releases forecast
printf '%s\n' '{"value":"tomorrow"}' >input.json
run=$(paradise invoke --profile job --input input.json forecast | jq -er .id)
paradise run forecast "$run"
paradise events forecast "$run"
paradise trace "$run"
paradise cancel forecast "$run"
```

Successful reads and mutations emit JSON. Events emit one JSON object per received event. Use `--after N` with the last received sequence to resume a bounded stream. An event-stream close can occur while a run is active. Query its status for the terminal outcome. A session turn can use `--profile session --session UUID`. Select the project with `--project NAME` before positional arguments. Use `eval "$(paradise completion bash)"` for command completion.

Remote commands report JSON errors on standard error. Exit 2 means invalid configuration or request, 3 means authentication or authorization failure, 4 means a missing resource, conflict or expired cursor, and 5 means a transport, service or response failure. A mutation is submitted once. If its delivery is uncertain, check the authoritative state before retrying.

## Validate and deploy an Agent

Run `paradise deploy --dry-run forecast/agent.json` to verify its signed artifact and run Kubernetes admission under the selected context. Run `paradise deploy forecast/agent.json` to create the Agent. Creation uses a create-only precondition. Check `paradise status forecast` for the observed generation and Ready condition. To update, pass `--uid UUID --resource-version VERSION` with the exact values from that read. Review a new status and preview if the API reports a conflict. The CLI does not retry mutations.

The trace command returns a JSON page of retained operation intervals for a run you own. To continue, pass the final span ID with `--after`. Sampling, expiry and erasure can produce an empty page. Streaming output is available from `paradise events`. [Inspection fields and access](trace-inspection.md)
