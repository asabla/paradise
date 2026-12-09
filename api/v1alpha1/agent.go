package v1alpha1

import (
	"github.com/asabla/paradise/api/spec"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

var GroupVersion = schema.GroupVersion{Group: "agents.paradise.dev", Version: "v1alpha1"}

func AddToScheme(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion, &Agent{}, &AgentList{}, &AgentRetirement{}, &AgentRetirementList{}, &AgentRelease{}, &AgentReleaseList{}, &AgentWorkspace{}, &AgentWorkspaceList{})
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}

// Agent is the desired deployment in the namespace of the request.
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
// +kubebuilder:validation:XValidation:rule="self.metadata.name.matches('^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$')",message="name must be a lowercase DNS label of 1 to 40 characters"
type Agent struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              spec.Deployment `json:"spec"`
	Status            AgentStatus     `json:"status,omitempty"`
}

// AgentStatus is reported by the controller through the status subresource.
type AgentStatus struct {
	// ObservedGeneration identifies the spec generation used for this observation.
	// +kubebuilder:validation:Minimum=0
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// RuntimeAccountUID identifies the account that co-owns the runtime resources.
	// The controller sets it after reconciling all ownership references.
	RuntimeAccountUID types.UID `json:"runtimeAccountUID,omitempty"`
	// SupportedCapabilities lists verified runtime capabilities for that generation.
	// Omission means there are no verified capabilities to advertise.
	// +listType=set
	SupportedCapabilities []Capability `json:"supportedCapabilities,omitempty"`
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// Capability identifies a supported runtime operation.
// +kubebuilder:validation:Enum=health
type Capability string

const CapabilityHealth Capability = "health"

// AgentList is the result of listing Agents.
// +kubebuilder:object:root=true
type AgentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Agent `json:"items"`
}
