# Deployment contract v1alpha1

The local CLI reads a JSON document and emits a Kubernetes List. A cluster
operator can also install the namespaced Agent CRD and submit the same spec
through the Kubernetes API.

```sh
kubectl apply -f config/crd/agents.paradise.dev_agents.yaml
kubectl wait --for=condition=Established crd/agents.agents.paradise.dev
kubectl -n tenant-demo apply --validate=strict -f examples/document-assistant.json
```

The example requires an existing namespace. Installing the CRD enables
storage and validation. Reconciliation belongs to the controller in #24.

| Field | Meaning |
| --- | --- |
| apiVersion | agents.paradise.dev/v1alpha1 |
| kind | Agent |
| metadata.name | DNS-compatible name, at most 40 characters |
| spec.framework | Recognized framework profile |
| spec.image | Registry repository and SHA-256 digest |
| spec.replicas | 1–5 |
| spec.resources.cpuMillicores | 100–4000 |
| spec.resources.memoryMiB | 128–8192 |
| spec.port | HTTP port, 1024–65535 |

Unknown fields fail validation. Namespace is an explicit operator input, not developer metadata. Image reference syntax validation is not image verification: image approval, allowed registries, signature checks and namespace authorization belong to the future admission and release layer.

## Runtime contract

The initial health-check convention is HTTP GET /healthz, returning 2xx when the runtime is healthy. Container applications must support non-root UID 10001, a read-only root filesystem and bounded temporary storage. The reference fixture implements only this health endpoint.

Future adapters will normalize session creation, invocation, streaming, cancellation and readiness. Each adapter must declare which capabilities it actually supports; unsupported operations must not report success.

## Rendered resources

- A dedicated ServiceAccount with automatic token mounting disabled.
- An internal ClusterIP Service with no public ingress.
- A Deployment with explicit CPU and memory requests and limits.
- A NetworkPolicy with no ingress or egress allow rules.

The initial renderer deliberately produces no external service access or cluster permissions. A trusted operator must add narrowly scoped connectivity for approved dependencies, configure applicable admission policy, and ensure that the selected namespace and resource names are authorized. Namespace choice and overwrite conflicts are not enforced by this local renderer.

## Verification

Run the unit tests before changing the contract. The tests exercise all recognized framework profiles, input rejection, namespace validation, and the security defaults. The local-cluster workflow exercises server-side validation and the status subresource on Kubernetes.


## Kubernetes identity, status and compatibility

The request namespace and API-server-assigned UID identify a particular Agent.
Kubernetes protects the name and namespace on update. Recreating the same name
produces a new UID. A controller must check owner UIDs before adopting or
modifying dependent objects. The CRD grants no roles or cross-namespace authority.

The API server defaults an omitted replica count to one. The local CLI still
requires its explicit input fields. Use strict field validation when submitting
objects to reject unknown fields. Image approval remains a separate admission
decision.

Write controller observations through the status subresource. A status write
cannot modify the spec. Capability claims apply to the observed generation.
An empty list advertises no verified capabilities. The only capability defined
in this alpha is the health endpoint already implemented by the reference
fixture. Framework profile selection does not advertise any capability.

The CRD serves and stores one version, v1alpha1. A breaking version requires a
separate served version, tested conversions in both directions and storage
migration before removing v1alpha1. Regenerate the CRD and deep-copy methods
with `./scripts/generate-agent-api`; `./scripts/check` verifies them against
the Go definitions.
