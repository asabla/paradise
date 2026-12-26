# Publishing a v0.5 candidate

Prepare `release/0.5.0-rc.1/acceptance.md`, `compatibility.md` and `changes.md` on the reviewed main commit. Record cluster versions, passing and excluded profiles, failure recovery evidence and outstanding site configuration. Close the implementation work items covered by that evidence before publication.

To build unsigned assets locally on Linux amd64, install the Go version in `.go-version`, Helm 4.3.3 and Syft 1.57.2, then run `scripts/package-candidate 0.5.0-rc.1 /tmp/paradise-candidate` with a new output directory. The distribution contains Linux amd64 and arm64 CLI binaries and release tools, the chart, and an operator archive. The archive contains the CRDs, Kubernetes configuration, database migrations, GitOps example and installation documentation from the same revision. The published control-plane image targets Linux amd64.

Dispatch the release workflow on main with the reviewed commit and candidate version.

```sh
gh workflow run release-candidate.yml --ref main -f revision="$(git rev-parse HEAD)" -f version=0.5.0-rc.1
```

The workflow signs the immutable GHCR image and OCI chart with GitHub Actions OIDC, generates SPDX inventories, attests the artifacts and verifies the packaged chart, operator manifests and image in a disposable Kubernetes cluster before creating the GitHub prerelease. Download its assets into one directory and verify the signed checksum list before using the binaries or chart.

```sh
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity https://github.com/asabla/paradise/.github/workflows/release-candidate.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
sha256sum -c SHA256SUMS
gh attestation verify paradise-linux-amd64 --repo asabla/paradise \
  --signer-workflow asabla/paradise/.github/workflows/release-candidate.yml
```

Read the verified `oci.json` for the image and chart digest references. Use `cosign verify` with the same certificate identity and issuer on each reference. The installation guide gives the namespace, issuer, TLS and policy inputs required by the chart.

Extract the verified `paradise-release-tools-linux-ARCH.tgz` for the
operator's Linux architecture. It includes `paradise-release-worker` and
`paradise-route` for staging and registering immutable releases,
`paradise-eval-job`, `paradise-eval-case` and `paradise-package` for offline
evaluation and observer packaging, and `paradise-admission` and
`paradise-gate-review` for the trusted site services. These commands use the
same operator credentials and project authorization as their source builds.
[Session routing](session-routing.md) · [Offline evaluation](offline-evaluation.md)
