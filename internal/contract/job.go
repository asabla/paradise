package contract

import (
	"errors"
	"math"
	"time"
)

// RenderJob snapshots an image and its resource limits into a single batch
// request. Project administrators provision the job account and network policy.
func RenderJob(m Manifest, namespace, name string, deadline int64) (Object, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if !kubeNamespace.MatchString(namespace) || !dnsName.MatchString(name) {
		return nil, errors.New("a Kubernetes namespace and a 1–40 character job name are required")
	}
	if deadline <= 0 || deadline > math.MaxInt64/int64(time.Second) {
		return nil, errors.New("timeout-seconds must be a positive representable duration")
	}
	labels := Object{
		"app.kubernetes.io/managed-by":         "paradise",
		"agents.paradise.dev/agent":            m.Metadata.Name,
		"agents.paradise.dev/workload-profile": "job",
	}
	pod := workloadPod("paradise-job", workloadContainer(m.Spec))
	pod["restartPolicy"] = "Never"
	return Object{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": Object{"namespace": namespace, "name": name, "labels": labels},
		"spec": Object{
			"parallelism": 1, "completions": 1, "backoffLimit": 0,
			"activeDeadlineSeconds": deadline, "podReplacementPolicy": "Failed",
			"template": Object{"metadata": Object{"labels": labels}, "spec": pod},
		},
	}, nil
}
