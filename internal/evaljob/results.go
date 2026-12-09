package evaljob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	core "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	strict "sigs.k8s.io/json"
)

func Results(ctx context.Context, c client.Client, key client.ObjectKey, uid, observer string, bundle []byte) (Run, error) {
	j, err := ownedJob(ctx, c, key, uid)
	if err != nil {
		return Run{}, err
	}
	receipt, inputs, err := evaluation.ExecutionInputs(bytes.NewReader(bundle))
	if err != nil {
		return Run{}, err
	}
	out := Run{JobUID: uid, State: terminal(j), Attempts: []CaseEvidence{}}
	pod := j.Spec.Template.Spec
	if j.Annotations["agents.paradise.dev/evaluation-bundle"] != receipt.BundleDigest || json.Unmarshal([]byte(j.Annotations["agents.paradise.dev/evaluation-artifact"]), &out.Artifact) != nil || out.Artifact.Image != receipt.Candidate || out.Artifact.ProvenanceDigest == "" || len(pod.Containers) != 1 || pod.Containers[0].Image != observer || len(pod.InitContainers) != 2 || pod.InitContainers[1].Image != receipt.Candidate {
		return Run{}, errors.New("evaluation provenance mismatch")
	}
	var pods core.PodList
	if err = c.List(ctx, &pods, client.InNamespace(key.Namespace), client.MatchingLabels{"batch.kubernetes.io/controller-uid": uid}); err != nil {
		return Run{}, err
	}
	observed := make(map[int]evaluation.Observation)
	for _, p := range pods.Items {
		if !owns(j, &p) {
			continue
		}
		i, err := strconv.Atoi(p.Annotations["batch.kubernetes.io/job-completion-index"])
		if err != nil || i < 0 || i >= len(inputs) {
			return Run{}, errors.New("invalid evaluation Pod index")
		}
		cand, _ := containerStatus(p.Status.InitContainerStatuses, "candidate")
		scorer, _ := containerStatus(p.Status.ContainerStatuses, "observer")
		attempt := CaseEvidence{Index: i, PodUID: string(p.UID), CandidateImageID: cand.ImageID, ObserverImageID: scorer.ImageID, Exit: -1}
		term := scorer.State.Terminated
		if term != nil {
			attempt.Exit = term.ExitCode
		}
		out.Attempts = append(out.Attempts, attempt)
		if p.Status.Phase != core.PodSucceeded || term == nil || term.ExitCode != 0 {
			continue
		}
		if cand.ImageID == "" || scorer.ImageID == "" || len(p.Spec.Containers) != 1 || p.Spec.Containers[0].Image != observer || len(p.Spec.InitContainers) != 2 || p.Spec.InitContainers[1].Image != receipt.Candidate {
			return Run{}, errors.New("observed image identity is incomplete")
		}
		var record struct {
			Case    string          `json:"case"`
			Output  json.RawMessage `json:"output,omitempty"`
			Failure string          `json:"failure,omitempty"`
		}
		issues, err := strict.UnmarshalStrict([]byte(term.Message), &record)
		if err != nil || len(issues) != 0 || record.Case != inputs[i].ID {
			return Run{}, errors.New("invalid observer receipt")
		}
		v := evaluation.Observation{Case: record.Case, Output: record.Output, Failure: record.Failure}
		if prev, ok := observed[i]; ok && (prev.Failure != v.Failure || !bytes.Equal(prev.Output, v.Output)) {
			return Run{}, errors.New("successful retries disagree")
		}
		observed[i] = v
	}
	sort.Slice(out.Attempts, func(i, j int) bool {
		a, b := out.Attempts[i], out.Attempts[j]
		if a.Index != b.Index {
			return a.Index < b.Index
		}
		return a.PodUID < b.PodUID
	})
	obs := evaluation.Observations{APIVersion: evaluation.Version, BundleDigest: receipt.BundleDigest, Cases: []evaluation.Observation{}}
	for i := range inputs {
		if v, ok := observed[i]; ok {
			obs.Cases = append(obs.Cases, v)
		}
	}
	if out.State == "completed" && len(obs.Cases) != len(inputs) {
		out.State = "incomplete"
	}
	raw, err := json.Marshal(obs)
	if err != nil {
		return Run{}, err
	}
	out.Results, err = evaluation.Replay(bytes.NewReader(bundle), bytes.NewReader(raw))
	return out, err
}
