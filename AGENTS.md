# Repository instructions

## Language

Use Go for the Paradise platform CLI, API, and Kubernetes control plane. Individual agent applications may use the language required by their framework.

## Commits

Use [Conventional Commits v1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).

## Pull requests

Focus the description on why the changes are needed. Do not add a heading for the rationale. Do not enumerate changed files, repeat validation steps that can be inferred from the diff or CI/CD, or use the description to track project progress. Limit the description to the scope of the changes.

If configuration changes, include a brief, direct example. Put additional information in PR comments when necessary.

## Engineering and design

Read [Engineering rigor and human attention](docs/engineering-rigor.md) before changing durable boundaries. Follow the [v0.5 implementation handoff](docs/harness-handoff.md) and its dependency graph. Do not self-approve high-impact changes, bypass CI or weaken acceptance criteria. For developer-facing interfaces, follow [Paradise design language](docs/design-language.md) and use the canonical semantic tokens.
