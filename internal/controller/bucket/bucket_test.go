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
	"strings"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	"github.com/despotic-labs/provider-garage/internal/clients/garage/garagetest"
)

func newBucket(alias string) *v1alpha1.Bucket {
	return &v1alpha1.Bucket{
		ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "app"},
		Spec:       v1alpha1.BucketSpec{ForProvider: v1alpha1.BucketParameters{GlobalAlias: alias}},
	}
}

func TestGarageSettings(t *testing.T) {
	ctx := context.Background()
	e := &external{garage: garagetest.NewClient(t)}
	cr := newBucket(garagetest.Unique(t, "settings"))

	if _, err := e.Create(ctx, cr); err != nil {
		t.Fatal(err)
	}
	meta.SetExternalCreateSucceeded(cr, time.Now())

	alias := cr.Spec.ForProvider.GlobalAlias
	steps := []struct {
		name   string
		params v1alpha1.BucketParameters
	}{
		{name: "Everything", params: v1alpha1.BucketParameters{
			Quotas:  &v1alpha1.BucketQuotas{MaxSize: ptr.To[int64](1 << 30), MaxObjects: ptr.To[int64](1000)},
			Website: &v1alpha1.BucketWebsite{IndexDocument: "index.html", ErrorDocument: ptr.To("404.html")},
			LifecycleRules: []v1alpha1.BucketLifecycleRule{
				{ID: "all", ExpirationDays: ptr.To[int64](14), AbortIncompleteMultipartUploadDays: ptr.To[int64](1)},
				{ID: "tmp", Prefix: ptr.To("tmp/"), ExpirationDays: ptr.To[int64](1)},
				{ID: "empty-prefix", Prefix: ptr.To(""), ExpirationDays: ptr.To[int64](90)},
			},
		}},
		{name: "FewerSettings", params: v1alpha1.BucketParameters{
			Quotas:         &v1alpha1.BucketQuotas{MaxSize: ptr.To[int64](1 << 20)},
			Website:        &v1alpha1.BucketWebsite{IndexDocument: "home.html"},
			LifecycleRules: []v1alpha1.BucketLifecycleRule{{ID: "all", AbortIncompleteMultipartUploadDays: ptr.To[int64](2)}},
		}},
		{name: "Nothing"},
	}

	for _, s := range steps {
		cr.Spec.ForProvider = s.params
		cr.Spec.ForProvider.GlobalAlias = alias

		if o, err := e.Observe(ctx, cr); err != nil || !o.ResourceExists || o.ResourceUpToDate {
			t.Fatalf("%s: want a difference before Update, got exists %t, upToDate %t, %v", s.name, o.ResourceExists, o.ResourceUpToDate, err)
		}
		if _, err := e.Update(ctx, cr); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		// If this isn't stable the provider would update the bucket forever.
		if o, err := e.Observe(ctx, cr); err != nil || !o.ResourceUpToDate {
			b, _ := e.garage.GetBucket(ctx, meta.GetExternalName(cr))
			t.Fatalf("%s: want no difference after Update, got upToDate %t, %v, bucket %+v", s.name, o.ResourceUpToDate, err, b)
		}
	}

	for range 2 { // The second one finds nothing to delete.
		if _, err := e.Delete(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	if o, err := e.Observe(ctx, cr); err != nil || o.ResourceExists {
		t.Fatalf("Observe after Delete: want a missing bucket, got %t, %v", o.ResourceExists, err)
	}
}

func TestGarageAliasTakenThenAdopted(t *testing.T) {
	ctx := context.Background()
	gc := garagetest.NewClient(t)
	e := &external{garage: gc}

	alias := garagetest.Unique(t, "taken")
	b, err := gc.CreateBucket(ctx, alias)
	if err != nil {
		t.Fatal(err)
	}

	cr := newBucket(alias)
	if _, err := e.Create(ctx, cr); err == nil || !strings.Contains(err.Error(), "external-name") {
		t.Errorf("Create should refuse a taken alias and explain adoption, got: %v", err)
	}
	if meta.GetExternalName(cr) != "" {
		t.Error("A refused Create should not adopt the bucket")
	}

	meta.SetExternalName(cr, b.ID)
	if o, err := e.Observe(ctx, cr); err != nil || !o.ResourceExists || !o.ResourceUpToDate {
		t.Errorf("Observe should adopt the bucket, got exists %t, upToDate %t, %v", o.ResourceExists, o.ResourceUpToDate, err)
	}

	if err := gc.DeleteBucket(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Observe(ctx, cr); err == nil {
		t.Error("Adopting a bucket that doesn't exist should be an error, not a new bucket")
	}
}
