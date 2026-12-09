# Immutable release records

An administrator can retain a namespaced `AgentRelease` for one exact Agent
UID and generation. Its immutable specification records the workload settings,
image digest, runtime protocol and the digest of the provenance attachment
in the image repository. Use the record's Kubernetes UID when referring to
it across restarts. A release name can be reused after deletion.

Install `config/crd/agents.paradise.dev_agentreleases.yaml`. The example below
captures a live Agent in one project. Supply the digest of its verified signed
provenance and the release name selected by the operator.

```sh
kubectl -n "$NAMESPACE" get agent "$AGENT" -o json |
  jq --arg release "$RELEASE" --arg proof "$PROVENANCE_DIGEST" '{
    apiVersion:"agents.paradise.dev/v1alpha1",kind:"AgentRelease",
    metadata:{name:$release,namespace:.metadata.namespace},
    spec:{agent:.metadata.name,agentUID:.metadata.uid,agentGeneration:.metadata.generation,
      provenanceDigest:$proof,protocolVersion:"paradise.runtime/v1",workload:.spec}
  }' | kubectl create -f -
```

Restrict create and delete permissions to trusted release writers. The
record persists when the source Agent is edited or replaced. Creating a
record captures a declaration. Admission verifies artifact trust, and rollout
readiness and promotion require their own observations and decisions.
