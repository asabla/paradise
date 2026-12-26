# Install the project control plane

The chart installs the namespaced Agent controller and project catalog API on Kubernetes 1.37.x. The tested toolchain is Helm 4.3.3 and Kubernetes 1.37.3 on Linux amd64. Use one release per managed project. Place the control-plane Pods in a dedicated infrastructure namespace. The release creates two roles and bindings in the project namespace. Its accounts have no cluster-wide role.

1. Provision the cluster, an enforcing CNI, the infrastructure namespace and the project namespace. Configure project Pod Security, default-deny policies, quotas and only the routes required for the chosen integrations. Apply `config/crd` as cluster administrator. The CRDs and namespaces remain administrator-owned across chart upgrades and uninstall.
2. Build the image with `docker build -f deploy/Dockerfile -t "$CONTROL_REPOSITORY:$REVISION" .` at the chosen Git revision. Push it and record the registry digest in the site configuration. The chart accepts an immutable image reference.
3. Configure the organization's Keycloak realm and API audience. Put `projects.json` in a ConfigMap in the infrastructure namespace. Configure the project's unique name, exact Kubernetes namespace, verified issuer and subject grants as described in the project access documentation. Create a TLS Secret for the API Service DNS name. Supply a `ca.crt` ConfigMap if the issuer uses private PKI.
4. Save the settings below in the site values and install. The API Service is internal. Configure authenticated HTTPS ingress separately if users need external access.

```yaml
image: registry.example.internal/paradise/control@sha256:<published-manifest-digest>
projectNamespace: alpha-project
api:
  issuer: https://identity.example.internal/realms/paradise
  audience: paradise-api
  projectPolicyConfigMap: project-policy
  tlsSecret: public-api-tls
  issuerCAConfigMap: site-ca
```

```sh
helm upgrade --install core deploy/charts/paradise -n paradise-system -f site-values.yaml --wait
kubectl -n paradise-system get deploy/core-api deploy/core-controller svc/core-api
```

For a published candidate, verify the release checksums and OCI references first.
Extract `paradise-installation.tgz` for the matching `config/` files and guides.
Substitute the downloaded `paradise-VERSION.tgz` for the chart directory in the
installation command. Use the control-plane image digest from the same release's
`oci.json`. [Candidate verification](candidate-publication.md)

For Argo CD, render `deploy/gitops/application.yaml.tmpl` with site values and a verified full Git commit in `PARADISE_GIT_REVISION`. Use an AppProject limited to the intended repository and namespaces. The example uses manual sync.

The catalog and base controller can run without a database. To enable mutations, provision an existing PostgreSQL database with the audit migrations in `config/audit`, an explicit retention duration, and a restricted audit writer. Set `api.auditDSNSecret` to an infrastructure Secret with a `dsn` key containing that writer’s connection string. Use `sslmode=verify-full` for remote databases. For private PKI set `api.auditCAConfigMap` and use `sslrootcert=/etc/paradise/audit-ca/ca.crt` in the DSN. Set `api.enableWorkspaces` to accept project workspace requests, and install the OpenShell worker separately to fulfill them. Set `api.enableRetirement` to authorize retirement requests and enable the controller to process them. Each switch grants only its corresponding namespaced permissions. Restart the API Deployment after rotating the writer credential. Checkpoints, routing and OpenShell use their own project database roles, TLS and storage policies. Install the trusted sandbox gateway, local inference or observability separately when needed. The chart creates no external accounts or database credentials. Apply the artifact admission and tenant policies before admitting untrusted application images.

## Enable the project portal

Set `api.portal.enabled: true` to serve the signed-in project pages from the
existing API Service. Put the Service behind your authenticated HTTPS gateway
and route `/projects` and the portal's static resources as described in the
[portal guide](project-portal.md). Users keep the same project assignments and
API audience. Existing workspace lifecycle settings also apply to the portal.

Add only the integrations that the site has configured. Use the same logical
project name as in `projects.json` for the two database readers.

```yaml
api:
  portal:
    enabled: true
    project: alpha
    runReaderDSNSecret: alpha-run-reader
    checkpointReaderDSNSecret: alpha-checkpoint-reader
    databaseCAConfigMap: database-ca
    workbenchMapConfigMap: workbench-map
```

Each reader Secret lives in the infrastructure namespace and provides a
`dsn` key. Provision separate project logins and apply the migrations for
[retained run inspection](run-explorer.md) and
[checkpoint history](checkpoint-storage.md#owner-scoped-session-history).
For private PKI, supply the database CA under the ConfigMap key `ca.crt` and use
`sslmode=verify-full&sslrootcert=/etc/paradise/portal/database-ca/ca.crt` in the
reader DSNs. Use a control-plane image built from a revision that contains the
matching portal flags.

The optional workbench ConfigMap supplies `workbenches.json`. Advertise an Agent
after the site gateway has its [runtime route and audience](project-portal.md#runtime-invocation-workbench).
## Enable signed deployments and routing changes

Install artifact admission for the project namespace and apply the audit
migrations for the operations you are enabling. The chart uses the existing
project grants for signed submissions and routing changes.

```yaml
api:
  auditDSNSecret: alpha-audit
  portal:
    enabled: true
  signedReleases:
    project: alpha
    trustConfigMap: alpha-release-trust
    certificateStores:
      release:
        - signing-ca.crt
    portalOrigin: https://portal.example.internal
    reviewKeySecret: alpha-portal-review
    promotionDSNSecret: alpha-promotion
    rollbackDSNSecret: alpha-rollback
    routingCAConfigMap: database-ca
    gateReviews: true
```

Create these resources in the infrastructure namespace. The trust ConfigMap
supplies `rules.json` and the public certificate keys listed under each
Notation CA store. The chart mounts individual files so the Notation store
contains regular certificate files. Roll the API after changing the trust
ConfigMap or review key. For a private registry CA, provide a bundle that
trusts both the registry and Keycloak in `api.issuerCAConfigMap`.

The review Secret supplies exactly 32 random bytes under `key`. Each routing
Secret supplies its own restricted connection under `dsn`. For private
database PKI, put `ca.crt` in the routing CA ConfigMap and use
`sslmode=verify-full&sslrootcert=/etc/paradise/routing/ca/ca.crt` in the routing
DSNs. Install the [signed submission](source-deployments.md),
[candidate promotion](project-portal.md#candidate-promotion) and
[rollback](session-routing.md#restore-a-previous-promotion) migrations for the
capabilities in use. Set `gateReviews: true` once the site's separate reviewer
gateway is configured.

For CLI-only signed submissions, set the project, trust ConfigMap, certificate
stores and audit Secret. Browser publishing needs the enabled portal, public
origin and review key. Add the promotion or rollback DSN only when the
corresponding database role is provisioned.

Helm uninstall removes the control-plane Deployments, Service, accounts and their namespaced RBAC. Existing Agents, workloads, CRDs, TLS keys, policies and persistent data remain under their existing owners. Verify retention and backups before deliberately removing an application or project namespace.

[Upgrade the control plane and roll back a compatible development release](upgrade-runbook.md).
