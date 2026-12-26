package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/evaljob"
	"github.com/asabla/paradise/internal/releasegate"
	"github.com/asabla/paradise/internal/routing"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type gateOptions struct {
	caseComparisons                                bool
	database, project, agent, release, worker      string
	revision                                       int64
	policy, baselinePath, baselineJob, baselineUID string
}
type gateReport struct {
	Decision  string              `json:"decision,omitempty"`
	Policy    string              `json:"policyDigest"`
	Candidate evaljob.Run         `json:"candidate"`
	Baseline  evaljob.Run         `json:"baseline"`
	Verdict   releasegate.Verdict `json:"verdict"`
}

func checkGate(ctx context.Context, c client.Client, o gateOptions, key client.ObjectKey, uid string, bundle []byte, trust admission.Trust) (gateReport, error) {
	var result gateReport
	policy, hash, err := releasegate.LoadPolicy(o.policy)
	if err != nil {
		return result, err
	}
	if err = evaljob.VerifyIsolation(ctx, c, key.Namespace); err != nil {
		return result, err
	}
	baselineFile, err := os.Open(o.baselinePath)
	if err != nil {
		return result, err
	}
	defer baselineFile.Close()
	raw, err := io.ReadAll(io.LimitReader(baselineFile, 16<<20+1))
	if err != nil || len(raw) > 16<<20 {
		return result, errors.New("invalid baseline bundle size")
	}
	collect := func(name, id string, document []byte) (evaljob.Run, error) {
		report, err := evaljob.Results(ctx, c, client.ObjectKey{Namespace: key.Namespace, Name: name}, id, policy.Observer, document)
		if err != nil {
			return report, err
		}
		proof, err := trust.Evidence(ctx, report.Artifact.Image, report.Artifact.ProvenanceDigest)
		if err != nil || proof != report.Artifact {
			return report, errors.New("evaluation provenance did not pass current verification")
		}
		return report, nil
	}
	if result.Candidate, err = collect(key.Name, uid, bundle); err != nil {
		return result, err
	}
	if result.Baseline, err = collect(o.baselineJob, o.baselineUID, raw); err != nil {
		return result, err
	}
	result.Verdict, err = releasegate.Compare(policy, result.Candidate, result.Baseline)
	result.Policy = hash
	if err != nil || o.database == "" {
		return result, err
	}
	db, err := routing.Open(ctx, o.database, o.project)
	if err != nil {
		return result, err
	}
	defer db.Close(ctx)
	evidence := routing.GateEvidence{Agent: o.agent, Release: o.release, Worker: o.worker, Revision: o.revision,
		Policy: hash, Image: result.Candidate.Artifact.Image, Provenance: result.Candidate.Artifact.ProvenanceDigest,
		CandidateEvidence: result.Verdict.CandidateEvidence, BaselineEvidence: result.Verdict.BaselineEvidence,
		CandidateJob: result.Candidate.JobUID, BaselineJob: result.Baseline.JobUID, State: result.Verdict.State, Reason: result.Verdict.Reason}
	if o.caseComparisons {
		expected, err := evaluation.ExpectationDigests(bytes.NewReader(bundle))
		if err != nil {
			return result, err
		}
		cases, err := result.Verdict.CaseComparisons(result.Candidate, result.Baseline, expected)
		if err != nil {
			return result, err
		}
		evidence.Comparison, err = json.Marshal(cases)
		if err != nil {
			return result, err
		}
	}
	result.Decision, err = db.RecordGate(ctx, evidence)
	return result, err
}
func outputGate(r gateReport) error {
	if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
		return err
	}
	if r.Verdict.State != "eligible" {
		return errors.New("release evaluation gate is " + r.Verdict.State)
	}
	return nil
}
