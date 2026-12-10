package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// AgentWorkspace records a project runtime's request to the trusted OpenShell service.
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
// +kubebuilder:selectablefield:JSONPath=".spec.owner.project"
// +kubebuilder:selectablefield:JSONPath=".spec.owner.issuer"
// +kubebuilder:selectablefield:JSONPath=".spec.owner.subject"
type AgentWorkspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              WorkspaceSpec   `json:"spec"`
	Status            WorkspaceStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="workspace ownership is immutable"
// +kubebuilder:validation:XValidation:rule="self.session == oldSelf.session",message="workspace session is immutable"
// +kubebuilder:validation:XValidation:rule="oldSelf.desired != 'Retired' || self.desired == 'Retired'",message="a retired workspace cannot reopen"
type WorkspaceSpec struct {
	Owner WorkspaceOwner `json:"owner"`
	// +kubebuilder:validation:Pattern="^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
	Session string `json:"session"`
	// +kubebuilder:validation:Enum=Running;Stopped;Retired
	Desired string `json:"desired"`
}
type WorkspaceOwner struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Project string `json:"project"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=2048
	Issuer string `json:"issuer"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	Subject string `json:"subject"`
}
type WorkspaceStatus struct {
	// +kubebuilder:validation:Minimum=1
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// +kubebuilder:validation:Enum=Pending;Running;Stopped;Missing;Retired;Unavailable
	Phase string `json:"phase,omitempty"`
	// NativeID identifies the OpenShell object created for this request.
	NativeID string `json:"nativeID,omitempty"`
}

// +kubebuilder:object:root=true
type AgentWorkspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentWorkspace `json:"items"`
}
