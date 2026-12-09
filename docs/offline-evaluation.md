# Run an offline candidate evaluation

The trusted Go evaluation controller creates an indexed Kubernetes Job. Each Pod runs one case against the exact signed candidate image on its runtime v1 job endpoint, with a separate local Keycloak test realm and observer. The candidate must accept the reference runtime arguments and the job capability. The observer sends only the case input. The deterministic evaluator compares its result with the versioned rubric outside the candidate Pod. A named `environment.definition.resultField` can select one top-level field from a structured result before comparison.

Use a dedicated namespace labeled `agents.paradise.dev/evaluation=offline` with restricted Pod Security, an enforcing CNI, namespace-wide ingress and egress denial, and an effective quota for both Pods and Jobs. Only infrastructure operators may change its configuration or schedule work there. Provide a tokenless `paradise-eval` service account. Keep production credentials and integrations out of the namespace.

Install an evaluation-only `paradise-eval-fixture` Secret containing the Keycloak realm import, local project policy and disposable test password. The realm and audience are `paradise-eval`, the project is `offline`, and the account is `fixture`. The candidate mounts only the policy entry. The observer mounts only the test password and dataset bundle. Each Pod's local database generates independent issuer keys. The integration fixture shows the complete setup.

Set `bundle.json` in an immutable Secret named `eval-` followed by the first 40 hexadecimal digits of the bundle SHA-256. The observer rechecks the full bundle digest and candidate reference. Use synthetic offline datasets. The controller needs namespaced Job creation, read and update, Pod and policy list, quota list and read access to the named Namespace. Site-controlled artifact policy, public verification keys and a trusted observer image whose entry point is `paradise-eval-case` are supplied to the controller.

```sh
paradise-eval-job --context "$CONTEXT" --namespace "$EVAL_NAMESPACE" --bundle bundle.json \
  --artifact-policy rules.json --trust-dir notation --provenance-digest "$PROOF" \
  --observer-image "$OBSERVER" --parallelism 2 --retries 1 --deadline 10m submit
paradise-eval-job --context "$CONTEXT" --namespace "$EVAL_NAMESPACE" --bundle bundle.json \
  --observer-image "$OBSERVER" --job "$JOB" --uid "$UID_OBSERVED" results
paradise-eval-job --context "$CONTEXT" --namespace "$EVAL_NAMESPACE" --job "$JOB" --uid "$UID_OBSERVED" cancel
```

The scheduler verifies the candidate's signature and signed provenance before creating a Job. Retries run in fresh Pods. Results include observed Pod UIDs, image IDs, per-case outcomes and source digests. The reporting path accepts receipts only from the observer in Pods owned by the exact Job UID. It rejects conflicting successful retries. Cancellation suspends the Job and preserves its history. Deadlines, missing receipts and evaluator errors cannot produce passing evidence. Each case receipt is limited to 3 KiB. Larger outputs yield an evaluator error. Archive the report before deleting its Job or Pods.

## Compare a candidate with a baseline

Use two independently completed Jobs in the operator-owned evaluation namespace. Keep the baseline bundle SHA-256, trusted observer image, critical case IDs, minimum pass rate, regression tolerance and review requirement in an administrator-owned JSON policy. Rates use integer basis points. A first release needs a separately executed baseline, which can use the same pinned candidate during initial qualification.

```json
{"apiVersion":"gates.paradise.dev/v1","baselineBundle":"sha256:<exact-baseline-bundle>","observer":"registry.example/paradise/observer@sha256:<digest>","criticalCases":["match"],"minPassBPS":10000,"maxRegressionBPS":0,"requireReview":true}
```

With the same context and namespace used for evaluation, run `paradise-eval-job` with `--job`, `--uid`, `--bundle`, `--baseline-job`, `--baseline-uid`, `--baseline-bundle`, `--gate-policy`, `--artifact-policy` and `--trust-dir`, followed by `gate`. The command recollects both Jobs directly from Kubernetes, verifies both OCI provenance records and emits the content-free case results, evidence digests and decision. It exits successfully only for an eligible decision.

Unknown or errored cases, missing execution evidence, incompatible revisions, failing critical cases and a pass rate below the hard minimum block promotion. A baseline regression beyond tolerance requires a separately audited override. A configured review requires approval even when the candidate meets its metrics. Site-specific thresholds are explicit in the policy file.
