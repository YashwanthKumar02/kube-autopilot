/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// PlatformServiceSpec is what a team asks for: run this image, this way, with this SLO.
// +kubebuilder:validation:XValidation:rule="self.team == oldSelf.team",message="team is immutable"
type PlatformServiceSpec struct {
	// image is the container image to run, e.g. ghcr.io/acme/checkout:1.4.2.
	// +kubebuilder:validation:MinLength=1
	Image string `json:"image"`

	// replicas is the minimum number of pods; the HPA may scale up to 3x this.
	// +kubebuilder:default=2
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +optional
	Replicas int32 `json:"replicas,omitempty"`

	// port the container listens on for HTTP traffic, /metrics, /healthz and /readyz.
	// +kubebuilder:default=8080
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	Port int32 `json:"port,omitempty"`

	// team owns the service; it is also the namespace everything is created in.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	Team string `json:"team"`

	// slo is the service level objective the alerts are built from.
	// +kubebuilder:default={}
	// +optional
	SLO SLO `json:"slo,omitzero"`

	// resources for the container. CPU requests are needed for the HPA to work.
	// +kubebuilder:default={requests:{cpu:"50m",memory:"64Mi"},limits:{memory:"128Mi"}}
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitzero"`
}

// SLO is the reliability target for the service.
type SLO struct {
	// availabilityTarget is the percentage of requests that must succeed, as a string
	// such as "99.5" (Kubernetes API conventions avoid floating point fields).
	// +kubebuilder:default="99.5"
	// +kubebuilder:validation:Pattern=`^9[0-9](\.[0-9]{1,3})?$`
	// +optional
	AvailabilityTarget string `json:"availabilityTarget,omitempty"`

	// latencyP99Ms is the 99th percentile latency target in milliseconds.
	// +kubebuilder:default=300
	// +kubebuilder:validation:Minimum=1
	// +optional
	LatencyP99Ms int32 `json:"latencyP99Ms,omitempty"`
}

// PlatformServiceStatus is what the operator last observed.
type PlatformServiceStatus struct {
	// observedGeneration is the spec generation this status was computed from.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// errorBudgetRemaining over the 30d SLO window, as a percentage such as "87.3%".
	// Empty when the operator runs without --prometheus-url or there is no traffic yet.
	// +optional
	ErrorBudgetRemaining string `json:"errorBudgetRemaining,omitempty"`

	// conditions: Ready (all pods available) and Degraded (pods missing or budget exhausted).
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=ps
// +kubebuilder:printcolumn:name="Team",type=string,JSONPath=`.spec.team`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Budget",type=string,JSONPath=`.status.errorBudgetRemaining`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// PlatformService is the Schema for the platformservices API
type PlatformService struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of PlatformService
	// +required
	Spec PlatformServiceSpec `json:"spec"`

	// status defines the observed state of PlatformService
	// +optional
	Status PlatformServiceStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// PlatformServiceList contains a list of PlatformService
type PlatformServiceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []PlatformService `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &PlatformService{}, &PlatformServiceList{})
		return nil
	})
}
