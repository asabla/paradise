# Upgrade and recover a project control plane

| Component | Compatibility exercised by the upgrade drill |
| --- | --- |
| Prior control plane and application | Chart 0.5.0-dev.1 at commit `cdc5ef6d726a62f9223670c4e4e5db5b7bdf0fd7`, including binaries rebuilt from that source |
| Destination | Chart 0.5.0-dev.2 and its matching API and controller images |
| Kubernetes and Helm | Kubernetes 1.37.3 (K3s), Helm 4.3.3 |
| Stored API and runtime | `agents.paradise.dev/v1alpha1`, `paradise.runtime/v1` |
| Database and identity | PostgreSQL 19.0, Keycloak 26.8.2 with TLS |

## Prepare

Record the current Helm revision, chart, values, image digests, project namespace, Agent UIDs, active sessions and their pinned application releases. Store credentials separately. Verify the candidate's signature and provenance against the site's release policy. Test a restore from a recent archive into independent storage and record its elapsed time and data age. Assess that result against the site's recovery objectives. [Project and cluster recovery](project-backups.md)

Review the rendered objects with `helm template`, `kubectl diff` and server-side dry-run. Check each service account's permitted operations in the project namespace. Size storage for backups, live and retained checkpoints, and workspace PVCs. Budget CPU, memory, volumes and Pod count for both old and new workers while sessions drain. Exercise one project's measured concurrency and trace volume against its quotas, pool sizes and sampling limits before increasing traffic.

## Roll forward

1. Retain a working application endpoint and verify an existing session through it. Apply compatible CRD additions first. Inspect stored versions with `kubectl get crd agents.agents.paradise.dev -o jsonpath='{.status.storedVersions}'`.
2. Apply each required additive SQL migration with its declared database owner and project parameters. Preserve its transaction boundary and verify the existing role grants. The Helm chart leaves databases and CRDs under operator control. A migration that rejects an existing schema requires investigation before another attempt.
3. Run `helm upgrade core deploy/charts/paradise -n paradise-system -f site-values.yaml --wait --timeout 5m`. Check API and controller Deployment readiness, verified image digests, an authenticated project read, a denied cross-project read, and the original application session identity.
4. Enable audited mutations only after confirming database TLS, the projected writer credential, audit retention and the least-privilege namespace bindings. Exercise one authorized request and compare its request ID, Kubernetes state and audit result. Confirm a denied request leaves the object untouched.
5. Promote application releases through their own gate. Preserve the previous worker while its pinned sessions are active. In-memory sessions depend on that worker's lifetime. A control-plane rollback does not reconstruct a replaced application process.

## Diagnose and roll back

If an audited mutation returns 503, check the API's readiness, PostgreSQL service endpoints, writer login, TLS chain and audit storage. Compare the request ID to the audit trail before retrying. Keep mutations disabled while the database is unavailable. Inspect Agent generation, observed generation, owner references and conditions before attributing a rollout failure to an application. A stale condition cannot establish current readiness.

Use `helm history core -n paradise-system` to identify the previous verified revision. Run `helm rollback core REVISION -n paradise-system --wait --timeout 5m`. Verify the restored image, the API and controller roles, original Agent UIDs, application session state and retained data. Leave additive schema upgrades in place when the previous binary can read them. For incompatible data, fence writes and restore the tested snapshot into independent storage before redirecting clients. Record the affected projects, release digests, recovery point, elapsed recovery time and unresolved requests in the incident record.

Run `scripts/test-helm-install` from a full checkout against the disposable development cluster. The drill builds both source revisions, keeps a previous application session paused during upgrade and rollback, removes the audit provider, restores an independent audit database and resumes the original run. Cluster and artifact restore procedures have separate drills.
