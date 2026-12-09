// Package spec contains the deployment fields shared by the CLI and the Kubernetes API.
package spec

// Deployment declares the desired configuration of a framework workload.
type Deployment struct {
	// Framework names a packaging profile recognized by the platform.
	// +kubebuilder:validation:Enum=eve;claude-agent-sdk;deep-agents;langgraph;google-adk;microsoft-agent-framework;openai-agents;pydantic-ai;ai-sdk;custom
	Framework string `json:"framework"`
	// Image identifies an immutable OCI artifact.
	// +kubebuilder:validation:Pattern="^[a-z0-9][a-z0-9.-]*(:[0-9]+)?/[a-z0-9][a-z0-9._/-]*@sha256:[a-f0-9]{64}$"
	Image string `json:"image"`
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	Replicas  int       `json:"replicas"`
	Resources Resources `json:"resources"`
	// +kubebuilder:validation:Minimum=1024
	// +kubebuilder:validation:Maximum=65535
	Port int `json:"port"`
}

// Resources sets per-replica compute requests and limits.
type Resources struct {
	// +kubebuilder:validation:Minimum=100
	// +kubebuilder:validation:Maximum=4000
	CPUMillicores int `json:"cpuMillicores"`
	// +kubebuilder:validation:Minimum=128
	// +kubebuilder:validation:Maximum=8192
	MemoryMiB int `json:"memoryMiB"`
}
