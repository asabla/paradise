package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// AgentRetirement requests removal of one exact revision in its own namespace.
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type AgentRetirement struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              RetirementSpec   `json:"spec"`
	Status            RetirementStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="a retirement target is immutable"
type RetirementSpec struct {
	// +kubebuilder:validation:Pattern="^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$"
	Agent string `json:"agent"`
	// +kubebuilder:validation:Type=string
	// +kubebuilder:validation:MinLength=1
	UID types.UID `json:"uid"`
	// +kubebuilder:validation:MinLength=1
	ResourceVersion string `json:"resourceVersion"`
}

type RetirementStatus struct {
	// +kubebuilder:validation:Enum=Prepared;Complete;Rejected
	Phase string `json:"phase,omitempty"`
	// RuntimeAccountUID is copied from the verified Agent observation before deletion.
	RuntimeAccountUID types.UID `json:"runtimeAccountUID,omitempty"`
	Reason            string    `json:"reason,omitempty"`
}

// +kubebuilder:object:root=true
type AgentRetirementList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentRetirement `json:"items"`
}
