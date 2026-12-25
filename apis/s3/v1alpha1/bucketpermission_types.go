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

// BucketPermissionParameters are the configurable fields of a BucketPermission.
// The IDs can't change once set, or the old grant would be left behind.
// +kubebuilder:validation:XValidation:rule="(has(self.read) && self.read) || (has(self.write) && self.write) || (has(self.owner) && self.owner)",message="grant at least one of read, write or owner"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.bucketId) || (has(self.bucketId) && self.bucketId == oldSelf.bucketId)",message="bucketId is immutable once set"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.accessKeyId) || (has(self.accessKeyId) && self.accessKeyId == oldSelf.accessKeyId)",message="accessKeyId is immutable once set"
type BucketPermissionParameters struct {
	// BucketID is the ID of the bucket to grant access to.
	// +crossplane:generate:reference:type=Bucket
	// +optional
	BucketID *string `json:"bucketId,omitempty"`

	// BucketIDRef references the Bucket to grant access to.
	// +optional
	BucketIDRef *xpv2.NamespacedReference `json:"bucketIdRef,omitempty"`

	// BucketIDSelector selects the Bucket to grant access to.
	// +optional
	BucketIDSelector *xpv2.NamespacedSelector `json:"bucketIdSelector,omitempty"`

	// AccessKeyID is the access key ID that receives the permissions.
	// +crossplane:generate:reference:type=Key
	// +optional
	AccessKeyID *string `json:"accessKeyId,omitempty"`

	// AccessKeyIDRef references the Key that receives the permissions.
	// +optional
	AccessKeyIDRef *xpv2.NamespacedReference `json:"accessKeyIdRef,omitempty"`

	// AccessKeyIDSelector selects the Key that receives the permissions.
	// +optional
	AccessKeyIDSelector *xpv2.NamespacedSelector `json:"accessKeyIdSelector,omitempty"`

	// Read allows reading objects.
	// +optional
	Read bool `json:"read,omitempty"`

	// Write allows writing and deleting objects.
	// +optional
	Write bool `json:"write,omitempty"`

	// Owner allows changing the bucket's settings, such as website access.
	// +optional
	Owner bool `json:"owner,omitempty"`
}

// BucketPermissionObservation are the observable fields of a BucketPermission.
type BucketPermissionObservation struct {
	Read  bool `json:"read,omitempty"`
	Write bool `json:"write,omitempty"`
	Owner bool `json:"owner,omitempty"`
}

// A BucketPermissionSpec defines the desired state of a BucketPermission.
type BucketPermissionSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              BucketPermissionParameters `json:"forProvider"`
}

// A BucketPermissionStatus represents the observed state of a BucketPermission.
type BucketPermissionStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 BucketPermissionObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A BucketPermission is the complete set of permissions a Key has on a Bucket.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,garage}
type BucketPermission struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BucketPermissionSpec   `json:"spec"`
	Status BucketPermissionStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// BucketPermissionList contains a list of BucketPermission
type BucketPermissionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BucketPermission `json:"items"`
}

// BucketPermission type metadata.
var (
	BucketPermissionKind             = reflect.TypeOf(BucketPermission{}).Name()
	BucketPermissionGroupKind        = schema.GroupKind{Group: Group, Kind: BucketPermissionKind}.String()
	BucketPermissionKindAPIVersion   = BucketPermissionKind + "." + SchemeGroupVersion.String()
	BucketPermissionGroupVersionKind = SchemeGroupVersion.WithKind(BucketPermissionKind)
)

func init() {
	SchemeBuilder.Register(&BucketPermission{}, &BucketPermissionList{})
}
