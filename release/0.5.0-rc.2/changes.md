# Paradise v0.5.0-rc.2

The second v0.5 release candidate adds a live project workbench and an operator distribution for installing it and managing signed agent releases.

- **Project workbench.** Discover assigned projects and inspect observed agent state. Invoke a deployed runtime, follow its run events, and revisit retained runs, sessions and workspaces.
- **Evaluation comparisons.** Review recorded candidate and baseline outcomes case by case alongside the gate decision. Project operators can review and apply eligible promotions and rollbacks.
- **Checkpoint history.** Session owners can inspect committed revisions, associated runs and successful recovery across runtime host instances for supported project stores.
- **Installation.** The Helm chart can configure the project portal and signed release operations. Release assets include the operator archive, Linux amd64 and arm64 CLI and release tools, SPDX inventories and a signed checksum manifest. The immutable control-plane image, runtime-host image and OCI chart are listed in `oci.json`.

Follow the [installation guide](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/helm-install.md) and [verification instructions](https://github.com/asabla/paradise/blob/v0.5.0-rc.2/docs/candidate-publication.md). The release assets include `compatibility.md` and `acceptance.md`.
