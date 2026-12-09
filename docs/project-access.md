# Project access

A Keycloak access token identifies a principal by its exact issuer and subject.
An administrator assigns that pair a role per project. A client-credentials
principal uses the same assignment mechanism. Tokens, request headers and
usernames cannot supply memberships.

| Project operation | Viewer | Developer | Operator |
| --- | --- | --- | --- |
| Read an Agent definition or rollout status | Allow | Allow | Allow |
| Submit, update or run an Agent | Deny | Allow | Allow |
| Stop, delete or roll back an Agent | Deny | Deny | Allow |
| Other operations, including membership changes and secret reads | Deny | Deny | Deny |

Pass `--project-policy /etc/paradise/projects.json` to `paradise-api` to
enable project reads. An example configuration for one project follows.

```json
{
  "projects": {
    "weather": {
      "namespace": "weather-agents",
      "assignments": [
        {"issuer": "https://id.example.org/realms/paradise", "subject": "4719948f-7519-40fb-a401-b3c7ac38f21a", "role": "viewer"}
      ]
    }
  }
}
```

Project and namespace names use Kubernetes DNS label syntax. Each project maps
to a distinct namespace. A principal may have different roles in different
projects. An absent assignment denies every operation. Mount the policy
read-only in the API process and limit writes at its source to administrators.
Replace the file atomically. Each request loads the current configuration;
a revoked membership takes effect on the next authorization decision. Invalid or
unreadable configuration fails closed. Startup requires a valid initial file.

The API uses its in-cluster service account or an explicitly supplied
`--kubeconfig`. In each configured namespace, apply
`config/project-reader/role.yaml` and bind the Role to the API service account.
It needs `get` and `list` on Agents. For example, with an existing API service account
in the `paradise-system` namespace:

```sh
kubectl -n weather-agents apply -f config/project-reader/role.yaml
kubectl -n weather-agents create rolebinding paradise-project-reader \
  --role=paradise-project-reader --serviceaccount=paradise-system:paradise-api
```

Authenticated project routes currently serve
`GET /v1/projects/{project}/agents/{name}` and
`GET /v1/projects/{project}/agents/{name}/status`. They return a definition
and a generation-stamped status respectively. A missing or invalid token
receives 401. A valid principal without a grant receives 403 even if the
project or Agent is absent. An authorized read of an absent Agent receives
404. A policy or storage failure returns 503. Services call the same
authorization function before touching data, using the resulting namespace.
The later lifecycle and runtime work items supply the operations in the matrix
that change or invoke an Agent.

Run `./scripts/test-project-access` after `./scripts/local up` for the
two-project acceptance suite. It creates a separate Keycloak realm instance,
two users, a client-credentials identity and two same-name Agents.

## Project Agent catalog

Request `GET /v1/projects/{project}/agents?limit=25` for one page. List access
uses the same project read roles as an individual definition and status. Bind
the updated reader Role in each served namespace to allow `list` on Agents.
The default page size is 25 and the accepted range is 1–100. The response has
an `items` array and, when more records exist, a `next` cursor. Pass its exact
value in `cursor` on the next request to the same project. Kubernetes supplies
the consistent list snapshot. Restart the list if its cursor expires.

Each entry contains the Agent name, UID, framework, generation, observed
generation and readiness. Readiness is null while deleting, while waiting for
the controller to observe a spec change, or when the current Ready condition
is missing or unknown. A current Ready condition supplies true or false.

Project read errors have a stable JSON `code`. Invalid query parameters or
cursors return `invalid_request` (400), a denied project returns
`project_access_denied` (403), and an absent authorized Agent returns
`agent_not_found` (404). An expired list snapshot returns `page_expired` (410).
Backend or policy failures return `service_unavailable` (503).

[Versioned API reference](project-api.md)

An authorized Agent status read includes `preconditions.uid` and
`preconditions.resourceVersion` from the same Kubernetes observation as the
status. Treat both strings as opaque. A metadata or status write can change
resourceVersion while generation stays the same. Recreating an Agent under
the same name gives it a new UID.

[Provision the project namespace](project-isolation.md) from the same
administrator-controlled project mapping.

Read `GET /v1/projects/{project}/agents/{agent}/revisions` with a rollout
status grant to discover the runtime images deployed for that Agent. A row is
a retained Kubernetes ReplicaSet, identified by UID. Its revision number comes
from the Deployment controller and can change on rollback. ReplicaSet cleanup
can remove history. Promotion evidence and immutable release records have
their own lifecycle.

The API follows the Agent and Deployment controller references before returning
rows. A label match alone grants no visibility. Missing or foreign Deployments
yield an empty page for an authorized Agent. A stale ReplicaSet observation
has a null ready replica count. Continue through pages containing a `next`
cursor, including an empty page produced by ownership filtering.
