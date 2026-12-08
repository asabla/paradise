# Engineering rigor and human attention

Paradise is durable software. Match engineering investment to the component's consequences of failure, replacement cost, dependents and maintenance cost. Reassess when dependencies or consequences change. A disposable implementation still requires validation of its output.

| Component | Investment and verification |
| --- | --- |
| Identity, tenancy, credentials, admission, sandbox ownership | Durable boundaries; independent authorization and denial specifications; real integration, concurrency and failure tests; human approval. |
| API, runtime and state contracts, migrations, reconciliation, release gates | Durable; documented invariants, versioning, compatibility checks, independent test oracles, restart, rollback and restore tests. |
| Telemetry attribution, privacy and evaluation evidence | Durable; correct identity and evidence, failure-visible behavior, redaction and retention tests. |
| Developer-facing CLI, design tokens and accessibility | Durable public experience; stable interfaces, conformance and task-flow tests, human polish review. |
| Replaceable fixtures, templates and presentation details | Isolate, maintain simple structure; verify their output and avoid hidden dependents. |

## Review modes

Evaluate each change separately for impact and detectability. Low impact + loud failure: Ship after automated checks; low impact + silent failure: Show and sample behavior. High impact + loud failure: Ask; verify that tests reject incorrect behavior, then review the diff. High impact + silent failure: Ask with human-owned specifications and expected results, review all relevant lines. When uncertain, escalate. Irreversible operations require human ownership regardless of lifespan. Review structural changes, crossed boundaries and dependencies in every mode.

The harness is not a substitute for human understanding. It must not approve its own high-risk specification or test oracle, bypass review, weaken tests to make a change pass, or silently change release criteria. A failing or missing test is not evidence of correctness. Use real integration tests where behavior depends on an actual service. Keep PRs small enough to explain, state uncertainties explicitly in comments, and follow AGENTS.md.

## Make rigor inexpensive

Provide one local check command and run it automatically in CI. Pin toolchains and dependency versions. Use standard conventions and clear boundaries; record decisions in ADRs. Automate reproducible test environments; use isolated fixtures and test credentials. Prefer behavioral assertions over brittle implementation snapshots. Negative tests for authorization and data integrity use benign fixtures and must fail closed. Any test waiver requires explicit human approval and a tracked reason.

Reference: [Where should human attention go?](https://blog.asabla.net/posts/talks/2026-11-16_where-should-human-attention-go/) and [the presentation](https://blog.asabla.net/talks/where-attention-goes/).
