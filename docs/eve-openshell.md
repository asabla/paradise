# Eve document sandbox

The Eve 1.10 provider binds one native Eve session to its operator-assigned Paradise run and workspace. It uses the project workspace API to start, stop, resume and retire compute. The document operation uses the private tool server, which checks both the recorded session and the exact workspace UID before running the installed helper. The workload receives no Kubernetes or native OpenShell gateway credentials.

```ts
import { defineSandbox } from "eve/sandbox";
import { OpenShell } from "./lib/openshell.mjs";

export const environment = OpenShell.environment();
export default defineSandbox(() => environment.open());
```

The trusted application worker reads its projected binding from `PARADISE_EVE_BINDING_FILE`. The JSON fields are `eveSession`, `project`, `session` and `run`. Set the two Paradise UUIDs from the authenticated host's recorded session and run. Limit the binding and the renewable project access token at `PARADISE_EVE_WORKSPACE_TOKEN_FILE` to that worker. Configure `PARADISE_EVE_PROJECT_ORIGIN` and `PARADISE_EVE_TOOLS_ORIGIN` as private project HTTPS services. Install the private CA in the Node process. Loopback HTTP is available for a colocated project API. The binding belongs to one owner and one run. Mount a new binding for a subsequent run.

The profile accepts `/usr/local/bin/paradise-document` with an empty environment and no stdin, under `/sandbox`. It streams the digest of the operator-mounted document. Reading the virtual file `/sandbox/document.sha256` performs the same authorized operation. Writes, deletes and other commands fail. Aborting the process cancels the HTTP request to the tool server. Idle suspension retains files. Reconnection verifies the stored workspace UID. Ending a session requests the existing audited retirement operation with a fresh resource version and requires the owner's operator role.
