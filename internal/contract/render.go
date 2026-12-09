package contract

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// Object is a JSON-compatible Kubernetes resource.
type Object map[string]any

type List struct {
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Items      []Object `json:"items"`
}

// Render returns resources without applying them to a cluster.
func Render(m Manifest, namespace string) (List, error) {
	if !dnsName.MatchString(namespace) {
		return List{}, errors.New("namespace must be a lowercase DNS label, 1–40 characters")
	}
	return render(m, namespace, "")
}

var kubeNamespace = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// RenderOwned binds workload selectors to an API-assigned UID in the Agent's namespace.
func RenderOwned(m Manifest, namespace, uid string) (List, error) {
	if !kubeNamespace.MatchString(namespace) || !kubeNamespace.MatchString(uid) {
		return List{}, errors.New("invalid Kubernetes namespace or owner UID")
	}
	return render(m, namespace, uid)
}

func render(m Manifest, namespace, uid string) (List, error) {
	if err := m.Validate(); err != nil {
		return List{}, err
	}
	name := m.Metadata.Name
	s := m.Spec
	labels := Object{"app.kubernetes.io/name": name, "app.kubernetes.io/managed-by": "paradise"}
	if uid != "" {
		labels["agents.paradise.dev/uid"] = uid
	}
	meta := Object{"name": name, "namespace": namespace, "labels": labels}
	container := workloadContainer(s)
	container["ports"] = []Object{{"name": "http", "containerPort": s.Port}}
	container["env"] = []Object{{"name": "PORT", "value": strconv.Itoa(s.Port)}}
	probe := Object{"httpGet": Object{"path": "/healthz", "port": "http"}, "periodSeconds": 10}
	container["readinessProbe"] = probe
	container["livenessProbe"] = probe
	pod := workloadPod(name, container)
	return List{APIVersion: "v1", Kind: "List", Items: []Object{
		{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": meta, "automountServiceAccountToken": false},
		{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": meta,
			"spec": Object{"podSelector": Object{"matchLabels": labels},
				"policyTypes": []string{"Ingress", "Egress"}, "ingress": []Object{}, "egress": []Object{}}},
		{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": meta,
			"spec": Object{"replicas": s.ServiceReplicas(), "selector": Object{"matchLabels": labels},
				"template": Object{"metadata": Object{"labels": labels}, "spec": pod}}},
		{"apiVersion": "v1", "kind": "Service", "metadata": meta,
			"spec": Object{"type": "ClusterIP", "selector": labels,
				"ports": []Object{{"name": "http", "port": s.Port, "targetPort": "http"}}}},
	}}, nil
}

func workloadContainer(s Spec) Object {
	resources := Object{"cpu": fmt.Sprintf("%dm", s.Resources.CPUMillicores), "memory": fmt.Sprintf("%dMi", s.Resources.MemoryMiB)}
	return Object{
		"name": "runtime", "image": s.Image,
		"resources": Object{"requests": resources, "limits": resources},
		"securityContext": Object{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
			"capabilities": Object{"drop": []string{"ALL"}},
		},
		"volumeMounts": []Object{{"name": "tmp", "mountPath": "/tmp"}},
	}
}

func workloadPod(account string, container Object) Object {
	return Object{
		"automountServiceAccountToken": false, "serviceAccountName": account,
		"securityContext": Object{
			"runAsNonRoot": true, "runAsUser": 10001, "runAsGroup": 10001,
			"seccompProfile": Object{"type": "RuntimeDefault"},
		},
		"containers": []Object{container},
		"volumes":    []Object{{"name": "tmp", "emptyDir": Object{"sizeLimit": "128Mi"}}},
	}
}
