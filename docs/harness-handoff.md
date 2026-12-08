# v0.5 implementation handoff

Release tracker: #2. The issue list is the scope, not a suggestion to invent extra features. `release/v0.5.json` is a validated, cycle-free dependency graph for the 52 implementation issues. The tracker and workstream checklists are linked in GitHub. Until native milestone and sub-issue metadata can be set, use the issue numbers and this graph; do not treat the markdown links as native relationships.

## Accepted direction

The agreed working baseline is Go for the platform, Kubernetes-native self-hosting, framework-neutral runtime contracts, OpenShell for isolated execution, centralized observability and evaluations, and the Paradise Eden-inspired design language. These are implementation commitments for v0.5, subject to normal review if evidence requires a change. The user accepted this direction for the time being; it does not establish unspecified security policy, recovery objectives, performance targets, or commercial provider authorization.

## Start conditions

- Review and merge the Go foundation and these standards. Do not base implementation on the initial empty main branch.
- Resolve human-owned invariants on the critical paths: tenant/role matrix, identity source, workload isolation boundary and approved network destinations, data retention and recovery objectives, release gate oracle, and artifact approval policy. Do not guess values for organization policy.
- Establish the supported local/test cluster and toolchain, including Go, container image builder, framework dependency managers, Helm and Kubernetes, and document exact supported versions. No production credentials or production cluster are needed for development.
- Use the accepted design direction and tokens as the baseline. Validate the rendered logo, components and actual user journeys before accepting the design workstream.

## Work protocol

1. Read AGENTS.md, the issue, its parent and dependencies. Work on a single well-scoped issue; do not silently widen scope. Read architecture and quality standards. If acceptance is ambiguous, state the uncertainty and ask for a decision when it changes a durable invariant.
2. Start ready items whose dependencies and review gates are satisfied. Bootstrap quality checks and local development before integrated services. Use separate branches/worktrees and avoid changing the same durable contract concurrently.
3. Make a small, coherent change. Use Go for platform components and the framework-native language only for adapter/customer applications. Keep dependencies explicit, pin versions, use architecture ADRs for changes to boundaries.
4. Validate requirements with appropriate automated checks; run real-cluster tests for behavior that requires Kubernetes, state or OpenShell. Keep unrelated or production systems out of test scope. Do not disable security controls, relax release gates or make live external changes as test shortcuts.
5. Open a focused Conventional Commit PR with rationale (no rationale heading), concise configuration example if applicable and a link to the issue. Put unverified assumptions and evidence links in comments when necessary. Never self-approve high-impact or hard-to-detect changes. Do not merge directly into the protected default branch; use the repository's review and CI process.
6. Keep the issue open until acceptance is demonstrated; record blockers precisely. Mark unsupported features honestly. Stop and request an owner decision if destructive or irreversible operations, security policy changes, licensing, provider credentials, or ambiguous critical requirements are involved.

## Release candidate exit

#64 is the final gate, not simply the last issue closed. Require passing contract, unit, integration, real-cluster, recovery, security, evaluation and accessibility checks; reproducible install and developer journey; complete supported framework/provider matrix; signed artifacts and documented limitations. Humans approve the release. Local inference and approved external-model adapters have different dependencies; no hidden cloud fallback is acceptable.

## Human decisions still needed

Document approval owners, target supported cluster versions, isolation model for untrusted tenants, retention/recovery requirements, resource/latency targets, supported framework language profiles and approved commercial provider use. These must be agreed before dependent release acceptance, not fabricated by the harness. Start unblocked work while these decisions are reviewed.
