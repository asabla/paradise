# Provision a project namespace

Projects in one administrative trust boundary may share a cluster. Use
separate clusters for mutually untrusted tenants. Keep the platform APIs,
controllers and their credentials in an operator namespace. Point a controller
at its target project with `--namespace` and grant its service account the
namespace Role through a RoleBinding. A project workload receives no control
plane service account or Kubernetes token.

Install the admission policies once on the supported Kubernetes version.
Their bindings select only namespaces labelled `agents.paradise.dev/project`.

```sh
kubectl apply -f config/tenancy/admission.yaml
```

Choose the project's namespace in the administrator's [project policy](project-access.md).
Supply the project's approved Kubernetes ResourceQuota hard limits as a JSON
object. A disposable example is shown below. Choose actual limits and storage
grants for the deployment.

```json
{"pods":"5","requests.cpu":"2","requests.memory":"2Gi","persistentvolumeclaims":"0"}
```

```sh
paradise provision-project --project weather --project-policy projects.json \
  --issuer https://id.example.org/realms/paradise --quota weather-quota.json
```

The command creates a dedicated namespace with restricted Pod Security,
installs an all-Pod ingress and egress deny policy, disables token mounting
on the default and batch service accounts and installs the supplied quota.
It waits for Kubernetes to account for the configured limits and checks the
admission policies through server-side dry runs before marking the namespace
ready. Pods cannot start during initial provisioning. Retry the command after
a failure. It refuses to adopt a namespace owned by another project.

Project admission rejects Pods with automatic token mounts or explicit service
account token projections. It rejects long-lived service account token Secrets.
Developer workloads receive no RBAC bindings. Direct Kubernetes administration
of a project, including changes to its quota, policies, storage grants or
namespace labels, belongs to the cluster operator.

NetworkPolicy must be enforced by the CNI. A project begins with no network
exceptions, including DNS. Administrators may add narrowly scoped ingress
and egress policies for approved destinations, protocols and ports. Network
policies are additive. Review the existing allows when changing an exception.
A storage quota bounds PVC creation. The operator separately provisions any
approved volumes and per-project database and object-store identities.

Run `./scripts/test-project-isolation` on a checkout cluster to provision two
projects and verify token and storage denial, ingress, egress, grant revocation
and idempotent provisioning with real Pods.

The same check starts a separate PostgreSQL fixture and gives each project Pod
its own database writer credential. It first verifies that TCP access requires
an explicit egress grant. Both clients then write the same session ID, restore
their own checkpoint bytes and receive a database permission denial when they
try to read the other project's database.

The two-project PostgreSQL fixture delivers a single Secret key to a
read-only volume. The client reopens that file on each new connection.
During a rotation the issuer changes the project login, and the old file
loses access before the kubelet projects the new value. The same Pod can
authenticate again once the update arrives.

The revocation test disables new logins at PostgreSQL before removing the
Secret. It checks the other project's access, the absence of cleartext in
the client Pod specification and logs, and the mount failure for a new Pod
that requires the missing credential. A deployment that must revoke active
database sessions also needs to terminate them at the database.

## Grant one service a credential and destination

The operator can enable `--enable-credential-grants` on the namespaced
controller. Restrict changes to NetworkPolicies, Pods, Deployments, Secrets and
the controller to trusted operators. Project users submit Agents through the
project interface. The destination namespace and its workload labels must also
be under trusted administration. NetworkPolicy allows traffic when any
applicable policy permits it. Use the provisioned default-deny project and an
enforcing CNI, and review other policies before adding a grant.

Read the Agent UID and image from its live definition. For example, an
administrator can approve one Secret key in project namespace `team-one` for
a TCP connection to Pods labelled `app.kubernetes.io/name=postgres` in
namespace `storage`. Supply the actual image digest and UID for the deployment.

```sh
kubectl -n team-one get agent assistant -o json | jq '{
  namespace:.metadata.namespace,agent:.metadata.name,uid:.metadata.uid,
  image:.spec.image,secret:"state-login",key:"password",
  destination:{namespace:"storage",app:"postgres",port:5432}
}' > grant.json
paradise render-credential-grant grant.json > policy.json
kubectl create -f policy.json
```

The operator-owned policy binds the digest, workload UID, Secret key and
destination to a Pod label. The controller checks the live policy on each
reconciliation, including its periodic check on idle services. Only the matching
service revision gets the label and the read-only file
`/run/paradise/credential/value`. Reopen the file for each new login. A missing
Secret or key prevents the new Pod from starting. Agent replacement or a new
image requires a matching approval. Standalone Jobs and session Pods do not
consume service credential grants.

Rotate at the issuer first, then replace the one key in the project Secret.
Use short-lived issuer credentials when available. For revocation, disable
the credential at its issuer, delete the grant policy, and wait for every Pod
selected by the deleted policy to terminate. Already-open connections follow
the backing service's rules. PostgreSQL rejects new password logins after
`NOLOGIN` and an operator must terminate existing sessions separately if
immediate disconnection is required. A failed rollout can keep prior Pods
alive. Check for these before declaring revocation complete. Record grants and
issuer-side changes in the operator audit system without recording secret values.
