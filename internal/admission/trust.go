// Package admission verifies workload artifacts using deployment-owned trust policy.
package admission

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/notaryproject/notation-go"
	"github.com/notaryproject/notation-go/dir"
	nregistry "github.com/notaryproject/notation-go/registry"
	"github.com/notaryproject/notation-go/verifier"
	"github.com/notaryproject/notation-go/verifier/trustpolicy"
	"github.com/notaryproject/notation-go/verifier/truststore"
	"github.com/opencontainers/go-digest"
	oci "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	strict "sigs.k8s.io/json"
)

const provenanceType = "application/vnd.in-toto+json"
const metadataLimit = 1024 * 1024

// Only the approved registry may supply manifests, layers and bearer challenges.
type registryTransport struct{ host string }

func (t registryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != t.host {
		return nil, errors.New("registry request outside approved HTTPS origin")
	}
	return http.DefaultTransport.RoundTrip(req)
}

type Rule struct {
	Repository string `json:"repository"`
	TrustStore string `json:"trustStore"`
	Signer     string `json:"signer"`
	Builder    string `json:"builder"`
}
type Policy struct {
	Rules []Rule `json:"rules"`
}
type Trust struct{ PolicyFile, TrustDirectory string }

type Evidence struct {
	Image            string `json:"image"`
	ProvenanceDigest string `json:"provenanceDigest"`
	Builder          string `json:"builder"`
	PolicySigner     string `json:"policySigner"`
}

func (t Trust) Verify(ctx context.Context, image string) error {
	_, err := t.Evidence(ctx, image, "")
	return err
}

// Evidence verifies the image and a signed provenance attachment. When a release
// already names an attachment, verify that digest rather than substituting another.
func (t Trust) Evidence(ctx context.Context, image, requiredProvenance string) (Evidence, error) {
	if requiredProvenance != "" {
		digestValue, err := digest.Parse(requiredProvenance)
		if err != nil || digestValue.Algorithm() != digest.SHA256 {
			return Evidence{}, errors.New("provenance requires a SHA-256 digest")
		}
	}

	name, sum, ok := strings.Cut(image, "@")
	d, err := digest.Parse(sum)
	if !ok || err != nil || d.Algorithm() != digest.SHA256 {
		return Evidence{}, errors.New("image requires an immutable SHA-256 digest")
	}
	data, err := os.ReadFile(t.PolicyFile)
	if err != nil {
		return Evidence{}, errors.New("artifact policy unavailable")
	}
	var p Policy
	if problems, err := strict.UnmarshalStrict(data, &p); err != nil || len(problems) > 0 {
		return Evidence{}, errors.New("invalid artifact policy")
	}
	var rule *Rule
	for i := range p.Rules {
		r := &p.Rules[i]
		if r.Repository != name {
			continue
		}
		if rule != nil || r.Builder == "" || r.TrustStore == "" || !strings.HasPrefix(r.Signer, "x509.subject:") || strings.Contains(r.Signer, "*") {
			return Evidence{}, errors.New("invalid repository trust rule")
		}
		rule = r
	}
	if rule == nil {
		return Evidence{}, errors.New("registry or repository is not approved")
	}
	repo, err := remote.NewRepository(name)
	if err != nil || repo.Reference.Reference != "" || repo.Reference.Registry+"/"+repo.Reference.Repository != name {
		return Evidence{}, errors.New("invalid repository")
	}
	repo.MaxMetadataBytes = metadataLimit
	repo.Client = &auth.Client{Client: &http.Client{Transport: registryTransport{repo.Reference.Registry}}}
	policy := trustpolicy.Document{Version: "1.0", TrustPolicies: []trustpolicy.TrustPolicy{{
		Name: "repository", RegistryScopes: []string{name}, SignatureVerification: trustpolicy.SignatureVerification{VerificationLevel: "strict"},
		TrustStores: []string{"ca:" + rule.TrustStore}, TrustedIdentities: []string{rule.Signer},
	}}}
	v, err := verifier.New(&policy, truststore.NewX509TrustStore(dir.NewSysFS(t.TrustDirectory)), nil)
	if err != nil {
		return Evidence{}, errors.New("invalid signer policy")
	}
	signed := func(ref string) (oci.Descriptor, error) {
		desc, _, err := notation.Verify(ctx, v, nregistry.NewRepository(repo), notation.VerifyOptions{ArtifactReference: ref, MaxSignatureAttempts: 12})
		return desc, err
	}
	subject, err := signed(image)
	if err != nil || subject.Digest != d {
		return Evidence{}, errors.New("image signature could not be verified")
	}
	verifiedAttachment := func(d digest.Digest) bool {
		attachment, err := signed(name + "@" + d.String())
		return err == nil && attachment.Digest == d && validProvenance(ctx, repo, attachment, subject, *rule)
	}
	receipt := Evidence{Image: image, Builder: rule.Builder, PolicySigner: rule.Signer}
	if requiredProvenance != "" {
		if !verifiedAttachment(digest.Digest(requiredProvenance)) {
			return Evidence{}, errors.New("recorded provenance could not be verified")
		}
		receipt.ProvenanceDigest = requiredProvenance
		return receipt, nil
	}
	// Bound the admission work even when a repository contains many attestations.
	accepted := errors.New("verified signed provenance")
	attempts := 0
	err = repo.Referrers(ctx, subject, provenanceType, func(refs []oci.Descriptor) error {
		for _, ref := range refs {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			attempts++
			if attempts > 16 {
				return errors.New("provenance search limit exceeded")
			}
			if ref.Digest.Validate() != nil || ref.Digest.Algorithm() != digest.SHA256 || ref.Size <= 0 || ref.Size > metadataLimit {
				continue
			}
			if verifiedAttachment(ref.Digest) {
				receipt.ProvenanceDigest = ref.Digest.String()
				return accepted
			}
		}
		return nil
	})
	if !errors.Is(err, accepted) {
		return Evidence{}, errors.New("signed provenance for the image and approved builder could not be verified")
	}
	return receipt, nil
}

func validProvenance(ctx context.Context, repo *remote.Repository, ref, subject oci.Descriptor, rule Rule) bool {
	if ref.Size <= 0 || ref.Size > metadataLimit {
		return false
	}
	data, err := content.FetchAll(ctx, repo.Manifests(), ref)
	if err != nil {
		return false
	}
	var manifest oci.Manifest
	if json.Unmarshal(data, &manifest) != nil || manifest.ArtifactType != provenanceType || manifest.Subject == nil || manifest.Subject.Digest != subject.Digest || len(manifest.Layers) != 1 {
		return false
	}
	layer := manifest.Layers[0]
	if layer.MediaType != provenanceType || layer.Size <= 0 || layer.Size > metadataLimit || layer.Digest.Validate() != nil || layer.Digest.Algorithm() != digest.SHA256 {
		return false
	}
	statement, err := content.FetchAll(ctx, repo.Blobs(), layer)
	return err == nil && checkStatement(statement, rule, subject.Digest.Encoded()) == nil
}

func checkStatement(data []byte, rule Rule, sum string) error {
	var st struct {
		Type          string `json:"_type"`
		PredicateType string `json:"predicateType"`
		Subject       []struct {
			Name   string            `json:"name"`
			Digest map[string]string `json:"digest"`
		} `json:"subject"`
		Predicate struct {
			RunDetails struct {
				Builder struct {
					ID string `json:"id"`
				} `json:"builder"`
			} `json:"runDetails"`
		} `json:"predicate"`
	}
	problems, err := strict.UnmarshalStrict(data, &st, strict.DisallowDuplicateFields)
	if err != nil || len(problems) > 0 || st.Type != "https://in-toto.io/Statement/v1" || st.PredicateType != "https://slsa.dev/provenance/v1" || len(st.Subject) != 1 || st.Subject[0].Name != rule.Repository || len(st.Subject[0].Digest) != 1 || st.Subject[0].Digest["sha256"] != sum || st.Predicate.RunDetails.Builder.ID != rule.Builder {
		return errors.New("provenance does not identify the approved release")
	}
	return nil
}
