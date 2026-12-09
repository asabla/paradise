package contract

import (
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

// RenderJob snapshots an image and its resource limits into a single batch
// request. Project administrators provision the job account and network policy.
func RenderJob(m Manifest, namespace, name string, deadline int64) (Object, error) {
	return renderBatch(m, namespace, name, deadline, "")
}

// RenderSession binds one bounded workload to its previously allocated session
// and checkpoint claim. Only administrators can provision or replace the claim.
func RenderSession(m Manifest, namespace, session string, deadline int64) (Object, error) {
	id, err := uuid.Parse(session)
	if err != nil || id == uuid.Nil || id.String() != session {
		return nil, errors.New("session must be a canonical nonzero UUID")
	}
	return renderBatch(m, namespace, "s-"+session, deadline, session)
}

func renderBatch(m Manifest, namespace, name string, deadline int64, session string) (Object, error) {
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
	container := workloadContainer(m.Spec)
	pod := workloadPod("paradise-job", container)
	if session != "" {
		labels["agents.paradise.dev/workload-profile"] = "session"
		labels["agents.paradise.dev/session"] = session
		container["env"] = []Object{{"name": "PARADISE_SESSION_ID", "value": session}, {"name": "PARADISE_CHECKPOINT_DIR", "value": "/var/lib/paradise/checkpoint"}}
		container["volumeMounts"] = append(container["volumeMounts"].([]Object), Object{"name": "checkpoint", "mountPath": "/var/lib/paradise/checkpoint"})
		pod["volumes"] = append(pod["volumes"].([]Object), Object{"name": "checkpoint", "persistentVolumeClaim": Object{"claimName": "session-" + session}})
		pod["securityContext"].(Object)["fsGroup"] = 10001
	}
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
