# Run an offline candidate evaluation

The [verified release tools bundle](candidate-publication.md) includes the
Job controller, observer binary and designated gate review service for the
same source revision.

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

## Enforce the decision during promotion

Install `config/routing/gates-v1.sql` as the project database owner after the routing migrations. Supply the existing project, database, writer, operator and router, and two separate restricted logins as `evaluator_role` and `review_role`. This replaces the operator's earlier promotion permission. Install it before granting release access in a v0.5 deployment. The owner activates the exact policy file digest with `paradise_gate.set_policy(hash)`. Each activation starts a new epoch. To designate a reviewer, insert their verified Keycloak issuer and subject in `paradise_gate.reviewers` and explicitly set `may_override`.

To record a decision, give the trusted evaluation process `--gate-database` pointing to its own login file, plus `--project`, `--agent-uid`, `--release-uid`, `--worker-uid` and `--revision`. It returns a decision UUID for collected evidence, including blocked decisions. A recorded decision binds the candidate and provenance digests, both evaluation evidence digests, Job UIDs, current routing revision and policy epoch.

To show the per-case comparison in the portal, apply the additive
`config/routing/gate-comparisons-v1.sql` migration after the promotion portal
migration. Supply the same `project_name`, `project_database`,
`evaluator_role` and `promotion_role`. Add `--gate-case-comparisons` to the
trusted evaluator's `gate` command with `--gate-database`. The case results
and decision commit together. Recollect the exact evidence to add a comparison
to an older decision whose routing revision and policy are still current.
Raw inputs and answers stay in the offline evaluation environment. Each row
reports the baseline and candidate pass/fail scores, the expected value
fingerprint and both output fingerprints. Case IDs outside the display format
use their one-based case number. Comparisons are absent for incompatible or
incomplete evidence.

Run `paradise-gate-review` with the project name, site Keycloak issuer and audience, project policy and the dedicated review database connection file. Supply `--tls-cert-file` and `--tls-key-file` on a network listener. A verified project operator who is also designated by the database owner can send `{"action":"override","reference":"CHANGE-55"}` to `POST /v1/projects/{project}/release-gates/{decision}/reviews`. Supported actions are approve, reject and override. The reference identifies the operator's change record. Approval satisfies ordinary review. Override requires a reviewable regression and the explicit override grant. A rejected or hard-blocked decision cannot promote.

Use `paradise-route` with the existing signed worker and readiness checks and pass `--gate-decision <uuid>` before `promote`. The database checks the exact worker, artifact, proof, revision, review and current policy before updating the route and recording the promotion in the same transaction. The previous release keeps its active sessions. A retry of the same accepted decision can confirm the current revision. A stale decision cannot restore older traffic.
