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

package bucketpermission

import (
	"context"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	apisv1alpha1 "github.com/despotic-labs/provider-garage/apis/v1alpha1"
	"github.com/despotic-labs/provider-garage/internal/clients/garage"
)

const (
	errTrackPCUsage = "cannot track ProviderConfig usage"
	errNewClient    = "cannot create Garage client"
)

// SetupGated adds a controller that reconciles BucketPermission managed resources with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o); err != nil {
			panic(errors.Wrap(err, "cannot setup BucketPermission controller"))
		}
	}, v1alpha1.BucketPermissionGroupVersionKind)
	return nil
}

// Setup adds a controller that reconciles BucketPermission managed resources.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	name := managed.ControllerName(v1alpha1.BucketPermissionGroupKind)

	opts := []managed.ReconcilerOption{
		managed.WithTypedExternalConnector[*v1alpha1.BucketPermission](&connector{
			kube:  mgr.GetClient(),
			usage: resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
		}),
		// The default initializer uses the resource's name as its external name.
		// A permission is identified by its bucket and key IDs instead.
		managed.WithInitializers(),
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
			mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, &v1alpha1.BucketPermissionList{}, o.MetricOptions.PollStateMetricInterval,
		)
		if err := mgr.Add(stateMetricsRecorder); err != nil {
			return errors.Wrap(err, "cannot register MR state metrics recorder for kind v1alpha1.BucketPermissionList")
		}
	}

	r := managed.NewReconciler(mgr, resource.ManagedKind(v1alpha1.BucketPermissionGroupVersionKind), opts...)

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(&v1alpha1.BucketPermission{}).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

type connector struct {
	kube  client.Client
	usage *resource.ProviderConfigUsageTracker
}

// Connect builds a Garage client from the resource's provider config.
func (c *connector) Connect(ctx context.Context, cr *v1alpha1.BucketPermission) (managed.TypedExternalClient[*v1alpha1.BucketPermission], error) {
	if err := c.usage.Track(ctx, cr); err != nil {
		return nil, errors.Wrap(err, errTrackPCUsage)
	}

	gc, err := garage.NewFromProviderConfig(ctx, c.kube, cr)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &external{garage: gc}, nil
}

// external manages a BucketPermission through the Garage admin API.
//
// TODO: every method is a stub. They fail on purpose, so a BucketPermission never
// reports Ready without existing in Garage.
type external struct {
	garage *garage.Client
}

func (e *external) Observe(_ context.Context, _ *v1alpha1.BucketPermission) (managed.ExternalObservation, error) {
	return managed.ExternalObservation{}, garage.ErrNotImplemented
}

func (e *external) Create(_ context.Context, _ *v1alpha1.BucketPermission) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, garage.ErrNotImplemented
}

func (e *external) Update(_ context.Context, _ *v1alpha1.BucketPermission) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, garage.ErrNotImplemented
}

func (e *external) Delete(_ context.Context, _ *v1alpha1.BucketPermission) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, garage.ErrNotImplemented
}

func (e *external) Disconnect(_ context.Context) error {
	return nil
}
