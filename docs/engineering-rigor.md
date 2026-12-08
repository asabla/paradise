# Engineering rigor and human attention

Paradise is durable software. Match engineering investment to the component's consequences of failure, replacement cost, dependents and maintenance cost. Reassess when dependencies or consequences change. A disposable implementation still requires validation of its output.

### Component responsibility

The steward in this table is the role responsible for the invariant. For an
Ask change, the maintainer records the human filling that role in the PR and
links their expected outcomes. A change crossing two boundaries involves both
stewards. Assignment to a role requires the owner's confirmation.

| Boundary | Responsible role | What makes it durable | Example change and review |
| --- | --- | --- | --- |
| Identity and project authorization | Identity owner | Every API caller depends on the meaning of a principal and role. A mistaken grant can succeed silently and persist in cached decisions. | Change role inheritance → Ask. Owner supplies the allowed and denied principal/project pairs, including users in multiple projects. |
| Tenant data and workload isolation | Tenant isolation owner | Stored records, network policy and shared services depend on the same tenant boundary. A mistaken read can look successful. | Change a project selector → Ask. Exercise two tenants with colliding object names and independent access expectations. |
| Admission, credentials and sandbox ownership | Workload security owner | Every deployment passes admission. A bypass or leaked grant outlives the controller request and affects running workloads. | Change artifact trust rules → Ask. Owner identifies which signed artifacts must be admitted and denied, including after revocation. |
| API, runtime and reconciliation | Control-plane and runtime owners | CLI, adapters and live resources depend on versioned field meanings. A controller can report readiness for the wrong generation. | Change status ownership → Ask. Specify expected status across a retry, an upgrade and an intervening spec change. |
| Storage, migrations and restore | State owner | Persistent data outlives binaries. Replacing a migration after writes may require restoration and replay. | Rewrite session keys → Ask. Owner identifies the records, links and tenant scope that must survive restore. |
| Evaluation and release promotion | Release owner | Future deployments trust the evidence and digest chosen here. A false pass can reach every consumer. | Change baseline comparison → Ask. Owner supplies expected decisions for passing, failing, stale and incomplete evidence. |
| Telemetry attribution, privacy and retention | Observability and data owners | Historical data is costly to reattribute or retract. Redaction, investigations and future evaluations depend on its provenance. | Change trace attribution → Ask. Owner supplies expected identities when workload metadata conflicts with authenticated context. |
| CLI and design tokens | Developer experience owner | Operators and portal views learn the same vocabulary and depend on stable behavior across releases. | Adjust label spacing → Show. Sample narrow layouts, focus and both themes. Reclassify changes to confirmation or scope. |
| Isolated examples and presentation fixtures | Owning feature maintainer | Cheap to regenerate while no external tool depends on their exact shape. Validate the output that other tests consume. | Correct a typo in example instructions → Ship after running the example. Reclassify a fixture adopted as a compatibility contract. |

## Review modes

Evaluate each change separately for impact and detectability. Low impact + loud failure: Ship after automated checks; low impact + silent failure: Show and sample behavior. High impact + loud failure: Ask; verify that tests reject incorrect behavior, then review the diff. High impact + silent failure: Ask with human-owned specifications and expected results, review all relevant lines. When uncertain, escalate. Irreversible operations require human ownership regardless of lifespan. Review structural changes, crossed boundaries and dependencies in every mode.

The harness is not a substitute for human understanding. It must not approve its own high-risk specification or test oracle, bypass review, weaken tests to make a change pass, or silently change release criteria. A failing or missing test is not evidence of correctness. Use real integration tests where behavior depends on an actual service. Keep PRs small enough to explain, state uncertainties explicitly in comments, and follow AGENTS.md.

### Evidence for each change

In the review, identify the affected invariant, downstream consumers, new
dependencies and trust boundaries. Describe the consequence if the change is
wrong and how someone would notice. Choose Ship, Show or Ask using the rules
above. Link the check, sample or owner's expected cases used for that choice.

For example, a rename in a CLI help message can be Ship when a smoke test
checks the documented command. A change to the namespace selected by that
command is Ask even if the diff is one line. The reviewer needs the owner's
scope examples and must inspect the selection and authorization paths.
Record the decision and reviewer in the PR discussion so the next contributor
can find the evidence.

## Make rigor inexpensive

Provide one local check command and run it automatically in CI. Pin toolchains and dependency versions. Use standard conventions and clear boundaries; record decisions in ADRs. Automate reproducible test environments; use isolated fixtures and test credentials. Prefer behavioral assertions over brittle implementation snapshots. Negative tests for authorization and data integrity use benign fixtures and must fail closed. Any test waiver requires explicit human approval and a tracked reason.

Reference: [Where should human attention go?](https://blog.asabla.net/posts/talks/2026-11-16_where-should-human-attention-go/) and [the presentation](https://blog.asabla.net/talks/where-attention-goes/).
