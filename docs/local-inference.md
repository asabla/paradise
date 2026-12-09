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
