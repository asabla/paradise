# Paradise v0.5.0-rc.1

This is the first Paradise release candidate. Developers can initialize a framework project, publish a signed OCI image, preview deployment under project policy, invoke a run, and inspect its status. Operators can manage access, evaluate releases and roll back to a previously admitted revision. Existing sessions remain pinned to their release.

- **Deployment and isolation.** The namespaced Agent API supports services, jobs and sessions. Keycloak identities receive explicit project roles. Admission checks immutable image references, signatures and build provenance. Workload credential grants bind an exact Agent UID and image revision to one Secret key and destination.
- **Frameworks and tools.** The runtime serves owner-scoped runs, ordered events, cancellation, approvals and versioned checkpoints. Framework-specific state, external-provider requirements and platform limits are described in the compatibility matrix.
- **Operations.** Project access controls apply to retained observations, feedback and evaluations. Operators select retention and backup settings. Deployment and rollback APIs record lifecycle audit events and check current authorization, resource versions and evaluation decisions.
- **Distribution.** The release includes Linux CLI binaries, the Helm chart, installation files, software bills of materials and a signed checksum manifest. Immutable OCI references and the source revision are listed in `oci.json`.

Use the [installation guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.1/docs/helm-install.md) and [quickstarts](https://github.com/asabla/paradise/blob/v0.5.0-rc.1/docs/quickstarts.md). The release assets include `compatibility.md` and `acceptance.md`.
