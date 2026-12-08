# Deployment contract v1alpha1

The initial input is a JSON document, not an installed Kubernetes CRD. The renderer emits a Kubernetes List; it does not submit that list to a cluster.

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

Run the unit tests before changing the contract. The tests exercise all recognized framework profiles, input rejection, namespace validation, and the security defaults. Kubernetes server-side schema validation and actual runtime deployment are outstanding integration tests.
