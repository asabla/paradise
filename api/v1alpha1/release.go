package v1alpha1

import (
	"github.com/asabla/paradise/api/spec"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// AgentRelease records one immutable worker specification in the Agent's project.
// Use the release object's UID for bindings that must survive a name being reused.
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:selectablefield:JSONPath=".spec.agentUID"
type AgentRelease struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              ReleaseSpec `json:"spec"`
}

// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="a release specification is immutable"
type ReleaseSpec struct {
	// +kubebuilder:validation:Pattern="^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$"
	Agent string `json:"agent"`
	// UID of the source Agent in this namespace.
	// +kubebuilder:validation:Type=string
	// +kubebuilder:validation:Pattern="^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
	AgentUID types.UID `json:"agentUID"`
	// +kubebuilder:validation:Minimum=1
	AgentGeneration int64 `json:"agentGeneration"`
	// ProvenanceDigest identifies the signed OCI attachment in the image repository.
	// +kubebuilder:validation:Pattern="^sha256:[0-9a-f]{64}$"
	ProvenanceDigest string `json:"provenanceDigest"`
	// +kubebuilder:validation:Enum="paradise.runtime/v1"
	ProtocolVersion string `json:"protocolVersion"`
	// Workload captures the source configuration including the immutable image.
	Workload spec.Deployment `json:"workload"`
}

// +kubebuilder:object:root=true
type AgentReleaseList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentRelease `json:"items"`
}
