# Project artifact admission

Run the Go HTTPS server in an operator-controlled environment with read-only
access to the approved repository rules and public signing certificates. Its
Kubernetes webhook checks every app, init and ephemeral container, including
image-backed volumes. Each image needs a fully qualified repository and SHA-256
digest. The server verifies the image signature, discovers signed OCI referrers
and requires an in-toto SLSA v1 statement for that same repository, digest and
builder. It uses Notation strict signature verification for both manifests.
Platform Pod Security and project workload policies still apply.

An example rules file granting one repository is shown below. Supply the real
repository, X.509 signer distinguished name and builder identity for the deployment.

```json
{"rules":[{
  "repository":"registry.example.org/team/worker",
  "trustStore":"release",
  "signer":"x509.subject: CN=Release signer,O=Example,C=US",
  "builder":"https://build.example.org/workers/release"
}]}
```

Install the public CA in a Notation trust store such as
`/etc/paradise/notation/truststore/x509/ca/release/signing-ca.crt`. Notation
requires regular certificate files in a regular store directory. Use a
read-only volume with this layout. The verifier reads the policy and
certificates again on each admission. Registry HTTPS uses the server's system
CA bundle, or the bundle selected through `SSL_CERT_FILE`. The current
client supports registry reads and authentication challenges on the approved
HTTPS origin with anonymous read access.

```sh
go build -o paradise-admission ./cmd/paradise-admission
./paradise-admission --listen :8443 --policy /etc/paradise/rules.json \
  --trust-dir /etc/paradise/notation --tls-cert /tls/tls.crt --tls-key /tls/tls.key
```

Expose this endpoint to the API server through an operator-managed Service
named `paradise-admission` in `paradise-system`, port 443, target port 8443.
The serving certificate must cover `paradise-admission.paradise-system.svc`.
Supply the CA for the serving certificate before registering the webhook.
For example, set the CA for the checked-in Service reference as follows.

```sh
kubectl create --dry-run=client -f config/admission/webhook.yaml -o json |
  jq --arg ca "$(base64 -w0 /tls/serving-ca.crt)" \
    '.webhooks[0].clientConfig.caBundle=$ca' | kubectl apply -f -
```

The binding applies to Pod creation and updates in namespaces labelled
`agents.paradise.dev/project`. Check an actual server-side Pod dry run in a
labelled test project before admitting traffic. Missing trust, invalid
provenance, registry failure or an unavailable webhook denies admission.
Existing Pods continue running. Restarts require new admission.

## Emergency policy change

An authorized owner records the project, repository, digest, justification,
approver and change request in the deployment's audit system. Update the
operator-owned rules or trust roots through the audited deployment process.
Run a dry-run admission for the intended digest and a denial case before
resuming rollout. The webhook returns its decision in API server audit
annotations. Enable Kubernetes metadata auditing for Pod admission, webhook
configuration and the resources delivering policy. Keep signing keys and
customer content out of audit records. Remove temporary trust after the
approved window and repeat the denial case.

## Record and recheck release evidence

Use the same verifier and public trust policy as the admission service to
identify the signed provenance attachment that qualified an immutable image.

```sh
paradise-admission verify --policy rules.json --trust-dir ./notation "$IMAGE" > evidence.json
paradise-admission verify --policy rules.json --trust-dir ./notation \
  --provenance-digest "$(jq -er .provenanceDigest evidence.json)" "$IMAGE"
```

Record the image, attachment digest and builder with the release. The second
command requires that particular attachment to pass current policy. An
unrelated acceptable attachment on the image cannot satisfy the request.
The receipt identifies what was verified and carries no promotion authority.
