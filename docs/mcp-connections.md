# Project MCP connections

The initial connection profile reads published business hours by weekday. An operator deploys a stateless MCP server and registers its HTTPS endpoint, private CA and dedicated bearer credential in one project. The local example serves synthetic hours from a fixed calendar.

```sh
go run ./examples/connections/office-hours --cert server.pem --key server.key --token-file office.token
```

The registry lives in an operator-controlled directory. CA and token filenames resolve relative to the registry. Grant egress only to the registered service. The project service reads the registry on every request and reads the downstream credential on every invocation.

```json
{
  "version": "paradise.connections/v1",
  "project": "alpha",
  "connections": [{
    "name": "office",
    "endpoint": "https://office.alpha.svc:9443/mcp",
    "caFile": "office-ca.pem",
    "tokenFile": "office.token",
    "approvalRequired": true
  }]
}
```

1. As the migration owner, run `config/connections/v1.sql` in the project database with psql variables `project`, `writer_role` and `retention_seconds`. Use a dedicated login for the writer. Schedule `SELECT paradise_connections.prune()` under the maintenance identity at the site's retention interval.
2. Start `paradise-connections` with `--project alpha --registry registry.json --database writer.dsn --project-policy projects.json --issuer ISSUER --audience CONNECTION_AUDIENCE --tls-cert-file public.pem --tls-key-file public.key`. Clients obtain a token for that audience. A project execution grant permits discovery and calls.
3. Read `GET /v1/projects/alpha/connections`. The catalog returns the tool, protocol version, review requirement and immutable configuration revision. The revision covers the project, endpoint, CA, token-file selection, tool and review mode.
4. An administrator can grant one invocation by inserting a UUID ticket, verified issuer and subject, reviewed revision, weekday and expiry into `paradise_connections.approvals`. PostgreSQL records the reviewer's database identity. Use separate credentials for approvals and the service.
5. Submit `{"weekday":"mon","revision":"REVIEWED_REVISION","approval":"TICKET_UUID"}` to `POST /v1/projects/alpha/connections/office/business-hours`. For a connection configured without approval, omit the ticket. A 409 calls for a new catalog read. An unavailable service or audit store returns 503. Once consumed, a ticket requires a fresh review to retry.

The service uses MCP 2026-07-28 discovery, validates the remote input and output schemas, then calls the single registered read-only tool. It accepts a weekday and returns a time range or `closed`. Each call has a 12-second deadline and bounded response sizes. Redirects, reconnects, client-supplied URLs, model sampling, callbacks and execution tools are outside the profile.

The audit store records the verified issuer and subject, connection revision, reviewer when applicable, outcome and request ID. An outstanding `received` record means the process stopped before it confirmed the outcome. Revoking the project grant, removing the connection or rotating its credential takes effect on the next call.
