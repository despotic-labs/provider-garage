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

package key

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	apisv1alpha1 "github.com/despotic-labs/provider-garage/apis/v1alpha1"
	"github.com/despotic-labs/provider-garage/internal/clients/garage"
)

const (
	errTrackPCUsage = "cannot track ProviderConfig usage"
	errNewClient    = "cannot create Garage client"

	errGetKey        = "cannot get key"
	errGenerateKey   = "cannot generate secret key"
	errCreateKey     = "cannot create key"
	errRenameKey     = "cannot rename key"
	errDeleteKey     = "cannot delete key"
	errAdoptNotFound = "no key has the ID in the crossplane.io/external-name annotation"
)

// SetupGated adds a controller that reconciles Key managed resources with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o); err != nil {
			panic(errors.Wrap(err, "cannot setup Key controller"))
		}
	}, v1alpha1.KeyGroupVersionKind)
	return nil
}

// Setup adds a controller that reconciles Key managed resources.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	name := managed.ControllerName(v1alpha1.KeyGroupKind)

	opts := []managed.ReconcilerOption{
		managed.WithTypedExternalConnector[*v1alpha1.Key](&connector{
			kube:  mgr.GetClient(),
			usage: resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
		}),
		// The default initializer uses the resource's name as its external name.
		// Ours is an access key ID, which Create derives from the UID.
		managed.WithInitializers(),
		managed.WithDeterministicExternalName(true),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithPollInterval(o.PollInterval),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))), //nolint:staticcheck // TODO(jbw976) Crossplane needs to update to the new events API, see https://github.com/crossplane/crossplane/issues/7152
	}

	if o.Features.Enabled(feature.EnableBetaManagementPolicies) {
		opts = append(opts, managed.WithManagementPolicies())
	}

	if o.Features.Enabled(feature.EnableAlphaChangeLogs) {
		opts = append(opts, managed.WithChangeLogger(o.ChangeLogOptions.ChangeLogger))
	}

	if o.MetricOptions != nil {
		opts = append(opts, managed.WithMetricRecorder(o.MetricOptions.MRMetrics))
	}

	if o.MetricOptions != nil && o.MetricOptions.MRStateMetrics != nil {
		stateMetricsRecorder := statemetrics.NewMRStateRecorder(
			mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, &v1alpha1.KeyList{}, o.MetricOptions.PollStateMetricInterval,
		)
		if err := mgr.Add(stateMetricsRecorder); err != nil {
			return errors.Wrap(err, "cannot register MR state metrics recorder for kind v1alpha1.KeyList")
		}
	}

	r := managed.NewReconciler(mgr, resource.ManagedKind(v1alpha1.KeyGroupVersionKind), opts...)

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(&v1alpha1.Key{}).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

type connector struct {
	kube  client.Client
	usage *resource.ProviderConfigUsageTracker
}

// Connect builds a Garage client from the resource's provider config.
func (c *connector) Connect(ctx context.Context, cr *v1alpha1.Key) (managed.TypedExternalClient[*v1alpha1.Key], error) {
	if err := c.usage.Track(ctx, cr); err != nil {
		return nil, errors.Wrap(err, errTrackPCUsage)
	}

	gc, err := garage.NewFromProviderConfig(ctx, c.kube, cr)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &external{garage: gc}, nil
}

// Connection secret keys.
const (
	secretKeyAccessKeyID     = "access-key-id"
	secretKeySecretAccessKey = "secret-access-key"
)

// external manages a Key through the Garage admin API.
//
// Key names aren't unique in Garage, so a key whose ID was lost can't be found
// again by name. We therefore choose the ID ourselves, derived from the
// resource's UID. If the provider stops between creating a key and saving its
// ID, the next Observe derives the same ID and finds the key.
type external struct {
	garage *garage.Client
}

func (e *external) Observe(ctx context.Context, cr *v1alpha1.Key) (managed.ExternalObservation, error) {
	k, err := e.find(ctx, cr)
	if err != nil || k == nil {
		return managed.ExternalObservation{}, err
	}

	// The name only differs after an interrupted Create.
	recovered := meta.GetExternalName(cr) != k.AccessKeyID
	meta.SetExternalName(cr, k.AccessKeyID)

	cr.Status.AtProvider = v1alpha1.KeyObservation{AccessKeyID: k.AccessKeyID}
	cr.Status.SetConditions(xpv2.Available())

	return managed.ExternalObservation{
		ResourceExists:          true,
		ResourceUpToDate:        k.Name == cr.Spec.ForProvider.Name,
		ResourceLateInitialized: recovered,
		ConnectionDetails:       connectionDetails(k),
	}, nil
}

// find returns the resource's key, or nil if it doesn't exist.
func (e *external) find(ctx context.Context, cr *v1alpha1.Key) (*garage.Key, error) {
	if id := meta.GetExternalName(cr); id != "" {
		k, err := e.garage.GetKey(ctx, id)
		if err == nil {
			return k, nil
		}
		if !garage.IsNotFound(err) {
			return nil, errors.Wrap(err, errGetKey)
		}
		// Somebody asked to adopt this ID. Creating a different key instead
		// would hide the mistake.
		if meta.GetExternalCreateSucceeded(cr).IsZero() {
			if meta.WasDeleted(cr) {
				return nil, nil
			}
			return nil, errors.New(errAdoptNotFound)
		}
	}

	k, err := e.garage.GetKey(ctx, nextID(cr))
	if garage.IsNotFound(err) {
		return nil, nil
	}
	return k, errors.Wrap(err, errGetKey)
}

func (e *external) Create(ctx context.Context, cr *v1alpha1.Key) (managed.ExternalCreation, error) {
	cr.Status.SetConditions(xpv2.Creating())

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errGenerateKey)
	}

	k := garage.Key{AccessKeyID: nextID(cr), SecretAccessKey: hex.EncodeToString(secret), Name: cr.Spec.ForProvider.Name}
	if err := e.garage.ImportKey(ctx, k); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errCreateKey)
	}

	meta.SetExternalName(cr, k.AccessKeyID)
	return managed.ExternalCreation{ConnectionDetails: connectionDetails(&k)}, nil
}

func (e *external) Update(ctx context.Context, cr *v1alpha1.Key) (managed.ExternalUpdate, error) {
	err := e.garage.RenameKey(ctx, meta.GetExternalName(cr), cr.Spec.ForProvider.Name)
	return managed.ExternalUpdate{}, errors.Wrap(err, errRenameKey)
}

func (e *external) Delete(ctx context.Context, cr *v1alpha1.Key) (managed.ExternalDelete, error) {
	cr.Status.SetConditions(xpv2.Deleting())

	err := e.garage.DeleteKey(ctx, meta.GetExternalName(cr))
	if garage.IsNotFound(err) {
		return managed.ExternalDelete{}, nil
	}
	return managed.ExternalDelete{}, errors.Wrap(err, errDeleteKey)
}

func (e *external) Disconnect(_ context.Context) error {
	return nil
}

// nextID returns the access key ID that Create uses, in Garage's own format.
// Garage never accepts a deleted ID again, so a replacement for a key that was
// deleted behind our back needs another ID. Including the current external name
// provides one that is still the same on every retry.
func nextID(cr *v1alpha1.Key) string {
	h := sha256.Sum256([]byte(string(cr.GetUID()) + "/" + meta.GetExternalName(cr)))
	return "GK" + hex.EncodeToString(h[:12])
}

func connectionDetails(k *garage.Key) managed.ConnectionDetails {
	return managed.ConnectionDetails{
		secretKeyAccessKeyID:     []byte(k.AccessKeyID),
		secretKeySecretAccessKey: []byte(k.SecretAccessKey),
	}
}
