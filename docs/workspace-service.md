# Project workspace requests

Enable `--enable-workspaces` on the authenticated project API with the project
policy and audit writer configuration. Install the AgentWorkspace CRD and the
`config/audit/workspaces-v1.sql` audit migration. Bind
`config/workspace/requester-role.yaml` to the project API identity in each
authorized project namespace. The request service can read and write desired
state. It has no upstream gateway credential or access to workspace status writes.

A project developer creates a request by sending PUT with an empty body to
`/v1/projects/PROJECT/workspaces/SESSION_UUID`. Repeating it returns the same
workspace UID. Owners can read, stop or resume their request while their run
permission is current. A project operator may retire the exact workspace.
Supply the returned UID in `X-Workspace-UID` and the quoted resource version
in `If-Match` on lifecycle POSTs. Retirement is terminal. API requests cannot
change the recorded project, issuer, subject or session. The response reports
`Pending` until the native lifecycle worker observes the current generation.

Use an operator-selected ResourceQuota for the project, including
`count/agentworkspaces.agents.paradise.dev`. Request delivery is independent
of native execution. Operators provide OpenShell access only to the trusted
lifecycle worker. The project API has no shell, image-selection or command
execution endpoint.
