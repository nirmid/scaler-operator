/*
Copyright 2025.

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

package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ScalingRuleSpec defines the desired state of ScalingRule
type ScalingRuleSpec struct {
	DeploymentName      string `json:"deploymentName"`
	Namespace           string `json:"namespace"`
	MinReplicas         int32  `json:"minReplicas"`
	MaxReplicas         int32  `json:"maxReplicas"`
	NatsMonitoringURL   string `json:"natsMonitoringURL"`
	Subject             string `json:"subject"`
	ScaleUpThreshold    int32  `json:"scaleUpThreshold"`
	ScaleDownThreshold  int32  `json:"scaleDownThreshold"`
	PollIntervalSeconds int32  `json:"pollIntervalSeconds"`
	HistoryLimit        int    `json:"historyLimit,omitempty"`
	// +optional
	CooldownSeconds int32 `json:"cooldownSeconds,omitempty"`
}

type ScaleEvent struct {
	// Time when the scaling event occurred.
	Time metav1.Time `json:"time"`
	// The number of replicas before the scaling event.
	FromReplicas int32 `json:"fromReplicas"`
	// The number of replicas after the scaling event.
	ToReplicas int32 `json:"toReplicas"`
	// Reason for the scaling event.
	Reason string `json:"reason"`
}

// ScalingRuleStatus defines the observed state of ScalingRule.
type ScalingRuleStatus struct {
	LastScaleTime   *metav1.Time `json:"lastScaleTime,omitempty"`
	CurrentReplicas int32        `json:"currentReplicas"`
	QueueHistory    []int        `json:"queueHistory,omitempty"`
	// +optional
	History []ScaleEvent `json:"history,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// ScalingRule is the Schema for the scalingrules API
type ScalingRule struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec defines the desired state of ScalingRule
	// +required
	Spec ScalingRuleSpec `json:"spec"`

	// status defines the observed state of ScalingRule
	// +optional
	Status ScalingRuleStatus `json:"status,omitempty,omitzero"`
}

// +kubebuilder:object:root=true

// ScalingRuleList contains a list of ScalingRule
type ScalingRuleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ScalingRule `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ScalingRule{}, &ScalingRuleList{})
}
