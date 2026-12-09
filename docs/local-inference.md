# In-cluster CPU inference

The local development profile serves SmolLM2-135M-Instruct with upstream
vLLM 0.35.0 on CPU. It exposes the OpenAI-compatible chat completions API as
`smollm2-local` with a 256-token context. The manifest reserves 2 GiB and
allows up to 5 GiB of RAM. Use an x86-64 or ARM64 node supported by the
upstream CPU image and a CNI that enforces Kubernetes NetworkPolicy.

Fetch the pinned Apache-2.0 model on an operator machine with network access.
The installer downloads safetensors, model configuration and tokenizer files,
checks every SHA-256 digest and excludes training code. Transfer the verified
files to a project-controlled PVC named `local-model` in the infrastructure
namespace. The serving Pod mounts it read-only. Source weights and licensing
are documented in the [upstream model card](https://huggingface.co/HuggingFaceTB/SmolLM2-135M-Instruct/tree/12fd25f77366fa6b3b4b768ec3050bf629380bac).

```sh
mkdir weights
./scripts/fetch-local-model weights
kubectl --context "$KUBE_CONTEXT" -n "$INFRA_NAMESPACE" apply -f dev/inference/vllm.yaml
kubectl --context "$KUBE_CONTEXT" -n "$INFRA_NAMESPACE" rollout status deploy/local-model
```

The service is reachable only from Pods carrying the model-gateway label in
the same operator-controlled namespace. All engine egress is denied. vLLM
runs offline, without a Kubernetes token or a provider credential. Keep direct
access to the engine limited to operators and the authenticated gateway.

On a disposable development cluster, `./scripts/test-local-inference` loads
and verifies the weights on a new PVC, starts the engine, checks a real chat
completion and verifies rejection of an unknown model. It removes its namespace
and test storage on exit.

## Authenticated model gateway

Run one gateway configuration per project. It exposes OpenAI-style
`models` and non-streaming `chat/completions` under
`/v1/projects/PROJECT/model/v1/`. The caller needs a current Keycloak access
token and the project's run permission. The service rechecks assignments
on each request and routes only to its configured model and local origin.
Install its ServiceAccount and namespaced access to the budget record before
deployment. Keep the engine and gateway in an operator-controlled namespace.
Set the gateway Pod label `app.kubernetes.io/name: paradise-model-gateway`.
Protect client traffic and tokens with TLS at ingress.

```sh
kubectl -n "$INFRA_NAMESPACE" apply -f config/inference/budget-rbac.yaml
kubectl -n "$INFRA_NAMESPACE" create configmap paradise-model-budget \
  --from-literal=project=alpha --from-literal=model=smollm2-local \
  --from-literal=dailyOutputTokens="$DAILY_OUTPUT_TOKENS" \
  --from-literal=day="$(date -u +%F)" --from-literal=reserved=0
paradise-model-gateway --issuer "$KEYCLOAK_ISSUER" --audience paradise-api \
  --project-policy /etc/paradise/projects.json --project alpha \
  --budget-namespace "$INFRA_NAMESPACE" --model smollm2-local \
  --backend "http://local-model.$INFRA_NAMESPACE.svc:8000" --listen :3101
```

The operator chooses the daily output-token allowance. Each accepted request
reserves its maximum output before inference. Reservations persist through
gateway restarts, including when a backend request fails. At UTC midnight the
next reservation starts the new day's balance. Concurrent gateways update the
same ConfigMap using its Kubernetes resource version. A missing or unreadable
budget stops inference. Each gateway logs the model, backend result, reserved
output and latency. It forwards the request's validated text fields and drops
all client credentials and headers.

## Inspect gateway metrics

Set `--metrics-subject SUBJECT` to the exact OIDC subject of a project member permitted to run inference. Its access token can scrape `GET /v1/projects/PROJECT/model/v1/metrics` over the gateway's authenticated service route. Removing the project grant revokes access on the next scrape. The endpoint is disabled by default.

Prometheus records request duration by bounded outcome, backend-reported input and output tokens, and the count of successful responses lacking a complete usage report. Scrape every replica and aggregate counters using rates so process restarts are handled correctly. The durable project budget continues to reserve the requested maximum output. Use the measured counters for actual usage. The metric labels contain only the outcome or token kind.
