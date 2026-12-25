/*
Copyright 2025 The Crossplane Authors.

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
	"reflect"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// KeyParameters are the configurable fields of a Key.
type KeyParameters struct {
	// Name is the key's display name in Garage. Garage does not require it to
	// be unique.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// KeyObservation are the observable fields of a Key.
type KeyObservation struct {
	// AccessKeyID is the S3 access key ID. The secret key is only ever written
	// to the connection secret.
	AccessKeyID string `json:"accessKeyId,omitempty"`
}

// A KeySpec defines the desired state of a Key.
type KeySpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              KeyParameters `json:"forProvider"`
}

// A KeyStatus represents the observed state of a Key.
type KeyStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 KeyObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Key is a Garage S3 access key. Its external name is the access key ID.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,garage}
type Key struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   KeySpec   `json:"spec"`
	Status KeyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KeyList contains a list of Key
type KeyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Key `json:"items"`
}

// Key type metadata.
var (
	KeyKind             = reflect.TypeOf(Key{}).Name()
	KeyGroupKind        = schema.GroupKind{Group: Group, Kind: KeyKind}.String()
	KeyKindAPIVersion   = KeyKind + "." + SchemeGroupVersion.String()
	KeyGroupVersionKind = SchemeGroupVersion.WithKind(KeyKind)
)

func init() {
	SchemeBuilder.Register(&Key{}, &KeyList{})
}
