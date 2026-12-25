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

package garage

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/despotic-labs/provider-garage/apis"
	s3v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	apisv1alpha1 "github.com/despotic-labs/provider-garage/apis/v1alpha1"
)

func TestNewFromProviderConfig(t *testing.T) {
	s := runtime.NewScheme()
	if err := corev1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := apis.AddToScheme(s); err != nil {
		t.Fatal(err)
	}

	spec := func(endpoint, key string) apisv1alpha1.ProviderConfigSpec {
		return apisv1alpha1.ProviderConfigSpec{
			Endpoint: endpoint,
			Credentials: apisv1alpha1.ProviderCredentials{
				Source: xpv2.CredentialsSourceSecret,
				CommonCredentialSelectors: xpv2.CommonCredentialSelectors{SecretRef: &xpv2.SecretKeySelector{
					SecretReference: xpv2.SecretReference{Name: "garage", Namespace: "crossplane-system"},
					Key:             key,
				}},
			},
		}
	}

	kube := fake.NewClientBuilder().WithScheme(s).WithObjects(
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "garage", Namespace: "crossplane-system"},
			Data:       map[string][]byte{"token": []byte("s3cr3t\n"), "blank": []byte("\n")},
		},
		&apisv1alpha1.ProviderConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "local", Namespace: "app"},
			Spec:       spec("http://local:3903", "token"),
		},
		&apisv1alpha1.ClusterProviderConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "default"},
			Spec:       spec("http://shared:3903/", "token"),
		},
		&apisv1alpha1.ClusterProviderConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "blank"},
			Spec:       spec("http://shared:3903", "blank"),
		},
	).Build()

	cases := map[string]struct {
		reason  string
		ref     *xpv2.ProviderConfigReference
		want    *Client
		wantErr bool
	}{
		"Namespaced": {
			reason: "A ProviderConfig should be read from the resource's own namespace.",
			ref:    &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "local"},
			want:   New("http://local:3903", "s3cr3t"),
		},
		"Cluster": {
			reason: "A ClusterProviderConfig should be usable from any namespace.",
			ref:    &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "default"},
			want:   New("http://shared:3903", "s3cr3t"),
		},
		"EmptyToken": {
			reason:  "A blank token should be rejected rather than sent to Garage.",
			ref:     &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "blank"},
			wantErr: true,
		},
		"Missing": {
			reason:  "A reference to a missing config should be an error.",
			ref:     &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "nope"},
			wantErr: true,
		},
		"UnknownKind": {
			reason:  "An unknown config kind should be an error.",
			ref:     &xpv2.ProviderConfigReference{Kind: "Nope", Name: "default"},
			wantErr: true,
		},
		"NoRef": {
			reason:  "A resource without a config reference should be an error.",
			wantErr: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cr := &s3v1alpha1.Bucket{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "app"}}
			cr.SetProviderConfigReference(tc.ref)

			got, err := NewFromProviderConfig(context.Background(), kube, cr)
			if (err != nil) != tc.wantErr {
				t.Errorf("\n%s\nNewFromProviderConfig(...): wantErr %t, got: %v", tc.reason, tc.wantErr, err)
			}
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(Client{}), cmpopts.IgnoreFields(Client{}, "http")); diff != "" {
				t.Errorf("\n%s\nNewFromProviderConfig(...): -want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
