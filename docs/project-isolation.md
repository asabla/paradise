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
