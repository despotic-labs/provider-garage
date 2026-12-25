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

package bucket

import (
	"context"
	"reflect"
	"slices"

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

	errGetBucket     = "cannot get bucket"
	errCreateBucket  = "cannot create bucket"
	errAliasTaken    = "cannot create bucket: the global alias belongs to another bucket. To adopt it, set the crossplane.io/external-name annotation to its ID"
	errAddAlias      = "cannot add global alias to bucket"
	errUpdateBucket  = "cannot update bucket"
	errDeleteBucket  = "cannot delete bucket"
	errAdoptNotFound = "no bucket has the ID in the crossplane.io/external-name annotation"
)

// SetupGated adds a controller that reconciles Bucket managed resources with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o); err != nil {
			panic(errors.Wrap(err, "cannot setup Bucket controller"))
		}
	}, v1alpha1.BucketGroupVersionKind)
	return nil
}

// Setup adds a controller that reconciles Bucket managed resources.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	name := managed.ControllerName(v1alpha1.BucketGroupKind)

	opts := []managed.ReconcilerOption{
		managed.WithTypedExternalConnector[*v1alpha1.Bucket](&connector{
			kube:  mgr.GetClient(),
			usage: resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
		}),
		// The default initializer uses the resource's name as its external name.
		// Garage generates the ID, so it is unknown until Create returns.
		//
		// If the provider stops before it saves that ID, the runtime refuses to
		// go on until a human sets the external name. That is on purpose: the
		// alias alone doesn't prove that the bucket is ours.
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
			mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, &v1alpha1.BucketList{}, o.MetricOptions.PollStateMetricInterval,
		)
		if err := mgr.Add(stateMetricsRecorder); err != nil {
			return errors.Wrap(err, "cannot register MR state metrics recorder for kind v1alpha1.BucketList")
		}
	}

	r := managed.NewReconciler(mgr, resource.ManagedKind(v1alpha1.BucketGroupVersionKind), opts...)

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(&v1alpha1.Bucket{}).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

type connector struct {
	kube  client.Client
	usage *resource.ProviderConfigUsageTracker
}

// Connect builds a Garage client from the resource's provider config.
func (c *connector) Connect(ctx context.Context, cr *v1alpha1.Bucket) (managed.TypedExternalClient[*v1alpha1.Bucket], error) {
	if err := c.usage.Track(ctx, cr); err != nil {
		return nil, errors.Wrap(err, errTrackPCUsage)
	}

	gc, err := garage.NewFromProviderConfig(ctx, c.kube, cr)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &external{garage: gc}, nil
}

// external manages a Bucket through the Garage admin API.
type external struct {
	garage *garage.Client
}

func (e *external) Observe(ctx context.Context, cr *v1alpha1.Bucket) (managed.ExternalObservation, error) {
	id := meta.GetExternalName(cr)
	if id == "" {
		return managed.ExternalObservation{}, nil
	}

	b, err := e.garage.GetBucket(ctx, id)
	if garage.IsNotFound(err) {
		// Somebody asked to adopt this ID. Creating an empty bucket instead
		// would hide the mistake.
		if !meta.WasDeleted(cr) && meta.GetExternalCreateSucceeded(cr).IsZero() {
			return managed.ExternalObservation{}, errors.New(errAdoptNotFound)
		}
		return managed.ExternalObservation{}, nil
	}
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, errGetBucket)
	}

	cr.Status.AtProvider = v1alpha1.BucketObservation{ID: b.ID, GlobalAliases: b.GlobalAliases}
	cr.Status.SetConditions(xpv2.Available())

	return managed.ExternalObservation{
		ResourceExists:   true,
		ResourceUpToDate: upToDate(&cr.Spec.ForProvider, b),
	}, nil
}

// Create only creates the bucket. Its settings differ from the desired ones
// afterwards, so the next reconcile calls Update.
func (e *external) Create(ctx context.Context, cr *v1alpha1.Bucket) (managed.ExternalCreation, error) {
	cr.Status.SetConditions(xpv2.Creating())

	b, err := e.garage.CreateBucket(ctx, cr.Spec.ForProvider.GlobalAlias)
	if garage.IsBucketExists(err) {
		return managed.ExternalCreation{}, errors.New(errAliasTaken)
	}
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errCreateBucket)
	}

	meta.SetExternalName(cr, b.ID)
	return managed.ExternalCreation{}, nil
}

func (e *external) Update(ctx context.Context, cr *v1alpha1.Bucket) (managed.ExternalUpdate, error) {
	id := meta.GetExternalName(cr)
	p := &cr.Spec.ForProvider

	if !slices.Contains(cr.Status.AtProvider.GlobalAliases, p.GlobalAlias) {
		if err := e.garage.AddBucketAlias(ctx, id, p.GlobalAlias); err != nil {
			return managed.ExternalUpdate{}, errors.Wrap(err, errAddAlias)
		}
	}

	return managed.ExternalUpdate{}, errors.Wrap(e.garage.UpdateBucket(ctx, id, desired(p)), errUpdateBucket)
}

// Delete fails while the bucket still holds objects, because Garage refuses.
func (e *external) Delete(ctx context.Context, cr *v1alpha1.Bucket) (managed.ExternalDelete, error) {
	cr.Status.SetConditions(xpv2.Deleting())

	err := e.garage.DeleteBucket(ctx, meta.GetExternalName(cr))
	if garage.IsNotFound(err) {
		return managed.ExternalDelete{}, nil
	}
	return managed.ExternalDelete{}, errors.Wrap(err, errDeleteBucket)
}

func (e *external) Disconnect(_ context.Context) error {
	return nil
}

// desired returns the settings the bucket should have. What the spec leaves out
// is turned off.
func desired(p *v1alpha1.BucketParameters) garage.BucketSettings {
	s := garage.BucketSettings{LifecycleRules: make([]garage.LifecycleRule, 0, len(p.LifecycleRules))}

	if q := p.Quotas; q != nil {
		s.Quotas = garage.Quotas{MaxSize: q.MaxSize, MaxObjects: q.MaxObjects}
	}

	if w := p.Website; w != nil {
		s.WebsiteAccess = garage.WebsiteAccess{Enabled: true, IndexDocument: &w.IndexDocument, ErrorDocument: w.ErrorDocument}
	}

	for i := range p.LifecycleRules {
		r := &p.LifecycleRules[i]
		g := garage.LifecycleRule{ID: r.ID, Status: "Enabled"}
		if r.Prefix != nil && *r.Prefix != "" {
			g.Filter = &garage.LifecycleFilter{Prefix: r.Prefix}
		}
		if r.ExpirationDays != nil {
			g.Expiration = &garage.LifecycleExpiration{Days: r.ExpirationDays}
		}
		if r.AbortIncompleteMultipartUploadDays != nil {
			g.Abort = &garage.LifecycleAbort{DaysAfterInitiation: *r.AbortIncompleteMultipartUploadDays}
		}
		s.LifecycleRules = append(s.LifecycleRules, g)
	}

	return s
}

// observed returns the settings the bucket has, in the same form as desired.
func observed(b *garage.Bucket) garage.BucketSettings {
	s := garage.BucketSettings{Quotas: b.Quotas, LifecycleRules: make([]garage.LifecycleRule, 0, len(b.LifecycleRules))}

	if b.WebsiteAccess && b.WebsiteConfig != nil {
		s.WebsiteAccess = garage.WebsiteAccess{Enabled: true, IndexDocument: &b.WebsiteConfig.IndexDocument, ErrorDocument: b.WebsiteConfig.ErrorDocument}
	}

	for _, r := range b.LifecycleRules {
		// An empty filter matches everything, like no filter.
		if r.Filter != nil && reflect.DeepEqual(*r.Filter, garage.LifecycleFilter{}) {
			r.Filter = nil
		}
		s.LifecycleRules = append(s.LifecycleRules, r)
	}

	return s
}

func upToDate(p *v1alpha1.BucketParameters, b *garage.Bucket) bool {
	return slices.Contains(b.GlobalAliases, p.GlobalAlias) && reflect.DeepEqual(desired(p), observed(b))
}
