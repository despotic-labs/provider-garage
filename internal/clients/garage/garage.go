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

// Package garage talks to the Garage admin API.
package garage

import (
	"context"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1alpha1 "github.com/despotic-labs/provider-garage/apis/v1alpha1"
)

const (
	errNoPCRef    = "no providerConfigRef set"
	errGetPC      = "cannot get ProviderConfig"
	errGetCPC     = "cannot get ClusterProviderConfig"
	errGetCreds   = "cannot get credentials"
	errEmptyToken = "the admin token is empty"
	errPCKindFmt  = "unsupported provider config kind: %s"
)

// ErrNotImplemented is returned by controllers that do not call Garage yet, so
// that a resource can never look ready when nothing was created.
var ErrNotImplemented = errors.New("not implemented yet")

// A Client for the Garage admin API v2.
//
// TODO: implement the bucket, key and permission calls. Decode responses
// leniently: newer Garage versions add fields.
type Client struct {
	Endpoint string
	Token    string
}

// NewFromProviderConfig returns a Client for the ProviderConfig or
// ClusterProviderConfig that the managed resource references.
func NewFromProviderConfig(ctx context.Context, kube client.Client, mg resource.ModernManaged) (*Client, error) {
	ref := mg.GetProviderConfigReference()
	if ref == nil {
		return nil, errors.New(errNoPCRef)
	}

	var spec apisv1alpha1.ProviderConfigSpec

	switch ref.Kind {
	case apisv1alpha1.ProviderConfigKind:
		pc := &apisv1alpha1.ProviderConfig{}
		if err := kube.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: mg.GetNamespace()}, pc); err != nil {
			return nil, errors.Wrap(err, errGetPC)
		}
		spec = pc.Spec
	case apisv1alpha1.ClusterProviderConfigKind:
		cpc := &apisv1alpha1.ClusterProviderConfig{}
		if err := kube.Get(ctx, types.NamespacedName{Name: ref.Name}, cpc); err != nil {
			return nil, errors.Wrap(err, errGetCPC)
		}
		spec = cpc.Spec
	default:
		return nil, errors.Errorf(errPCKindFmt, ref.Kind)
	}

	data, err := resource.CommonCredentialExtractor(ctx, spec.Credentials.Source, kube, spec.Credentials.CommonCredentialSelectors)
	if err != nil {
		return nil, errors.Wrap(err, errGetCreds)
	}

	token := strings.TrimSpace(string(data))
	if token == "" {
		return nil, errors.New(errEmptyToken)
	}

	return &Client{Endpoint: strings.TrimRight(spec.Endpoint, "/"), Token: token}, nil
}
