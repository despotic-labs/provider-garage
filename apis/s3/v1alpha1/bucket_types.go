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

// BucketQuotas limit how much a Bucket can hold. An unset limit is unlimited.
type BucketQuotas struct {
	// MaxSize is the maximum total size of the bucket's objects, in bytes.
	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxSize *int64 `json:"maxSize,omitempty"`

	// MaxObjects is the maximum number of objects in the bucket.
	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxObjects *int64 `json:"maxObjects,omitempty"`
}

// BucketWebsite serves a Bucket's objects through Garage's website endpoint,
// readable by anyone who can reach it.
type BucketWebsite struct {
	// IndexDocument is the object served for a request to a directory.
	// +kubebuilder:default="index.html"
	// +optional
	IndexDocument string `json:"indexDocument,omitempty"`

	// ErrorDocument is the object served when the requested one is missing.
	// +optional
	ErrorDocument *string `json:"errorDocument,omitempty"`
}

// A BucketLifecycleRule expires objects or aborts stale uploads.
// +kubebuilder:validation:XValidation:rule="has(self.expirationDays) || has(self.abortIncompleteMultipartUploadDays)",message="set expirationDays, abortIncompleteMultipartUploadDays or both"
type BucketLifecycleRule struct {
	// ID identifies the rule within the bucket.
	// +kubebuilder:validation:MinLength=1
	ID string `json:"id"`

	// Prefix limits the rule to objects whose key starts with it. The rule
	// applies to the whole bucket when unset.
	// +optional
	Prefix *string `json:"prefix,omitempty"`

	// ExpirationDays deletes objects this many days after they were written.
	// +kubebuilder:validation:Minimum=1
	// +optional
	ExpirationDays *int64 `json:"expirationDays,omitempty"`

	// AbortIncompleteMultipartUploadDays aborts multipart uploads still
	// unfinished this many days after they started.
	// +kubebuilder:validation:Minimum=1
	// +optional
	AbortIncompleteMultipartUploadDays *int64 `json:"abortIncompleteMultipartUploadDays,omitempty"`
}

// BucketParameters are the configurable fields of a Bucket.
type BucketParameters struct {
	// GlobalAlias is the name S3 clients use for the bucket. It is unique
	// across the whole Garage cluster, not per namespace, and can't be changed.
	// +kubebuilder:validation:MinLength=3
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="globalAlias is immutable"
	GlobalAlias string `json:"globalAlias"`

	// Quotas limit the bucket's size and object count.
	// +optional
	Quotas *BucketQuotas `json:"quotas,omitempty"`

	// Website enables anonymous read access through the website endpoint.
	// Website access is disabled when unset.
	// +optional
	Website *BucketWebsite `json:"website,omitempty"`

	// LifecycleRules expire objects and abort stale uploads.
	// +listType=map
	// +listMapKey=id
	// +optional
	LifecycleRules []BucketLifecycleRule `json:"lifecycleRules,omitempty"`
}

// BucketObservation are the observable fields of a Bucket.
type BucketObservation struct {
	// ID is the identifier Garage generated for the bucket.
	ID string `json:"id,omitempty"`

	// GlobalAliases are all of the bucket's global aliases.
	GlobalAliases []string `json:"globalAliases,omitempty"`
}

// A BucketSpec defines the desired state of a Bucket.
type BucketSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              BucketParameters `json:"forProvider"`
}

// A BucketStatus represents the observed state of a Bucket.
type BucketStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 BucketObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Bucket is a Garage bucket. Its external name is the ID Garage generates.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,garage}
type Bucket struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BucketSpec   `json:"spec"`
	Status BucketStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// BucketList contains a list of Bucket
type BucketList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Bucket `json:"items"`
}

// Bucket type metadata.
var (
	BucketKind             = reflect.TypeOf(Bucket{}).Name()
	BucketGroupKind        = schema.GroupKind{Group: Group, Kind: BucketKind}.String()
	BucketKindAPIVersion   = BucketKind + "." + SchemeGroupVersion.String()
	BucketGroupVersionKind = SchemeGroupVersion.WithKind(BucketKind)
)

func init() {
	SchemeBuilder.Register(&Bucket{}, &BucketList{})
}
