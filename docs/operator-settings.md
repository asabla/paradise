# Project administrator settings

Serve one project at `/settings/PROJECT` with the separate `paradise-settings` binary. An identity-aware ingress must authenticate browser sessions and supply the verified user's access token on every request. Use an administrator-specific Keycloak audience. Provision an operator-controlled file containing the exact administrator subject. Mount the project policy ConfigMap key `projects.json` as the policy used by the project API. Use a normal projected volume so that consumers can observe updates.

For example, with a project named weather, deploy the process in its policy namespace with these arguments.

```sh
paradise-settings --listen :8443 --origin https://settings.example.org \
  --tls-cert-file /tls/tls.crt --tls-key-file /tls/tls.key \
  --issuer https://identity.example.org/realms/paradise --audience paradise-settings \
  --admin-subject-file /admin/subject --project weather --policy-namespace weather \
  --policy-configmap settings-policy --audit-writer /audit/writer --audit-reader /audit/reader
```

Bind the settings ServiceAccount to `config/settings/role.yaml` in the policy namespace. For deployments with a separate project namespace, bind the model ConfigMap read and workspace list rules there. Kubernetes grants update access to the entire named ConfigMap. Use a dedicated ConfigMap containing only this project's policy when the project has its own administrator. The administrator process verifies the project, issuer, subject, origin and reviewed object revision before applying a change.

Install the audit migrations through `deployments-v1.sql`, then apply `settings-v1.sql`. Provision a dedicated reader with `grant-reader.sql`. Run `psql -v reader_role=weather_audit_reader -v project_name=weather -f config/audit/grant-settings-reader.sql` as the migration owner. Mount that connection and the restricted audit writer connection in separate files.

The review displays the subject, project role and separate runtime approval grant. Applying a change requires the same administrator and the exact subject within five minutes. Refresh a stale review. A successful response confirms the authoritative ConfigMap write. The project API enforces it once Kubernetes refreshes its projected volume. The settings page reports the configured model budget, observed workspace phases, audit retention and the 30 most recent retained project events. A missing model budget or unavailable workspace inventory is shown on the page.
