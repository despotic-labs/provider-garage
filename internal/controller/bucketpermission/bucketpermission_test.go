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
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	"github.com/despotic-labs/provider-garage/internal/clients/garage"
	"github.com/despotic-labs/provider-garage/internal/clients/garage/garagetest"
)

func TestUnresolved(t *testing.T) {
	e := &external{}
	cr := &v1alpha1.BucketPermission{}

	if _, err := e.Observe(context.Background(), cr); err == nil {
		t.Error("Observe without IDs should be an error")
	}
	now := metav1.Now()
	cr.SetDeletionTimestamp(&now)
	if o, err := e.Observe(context.Background(), cr); err != nil || o.ResourceExists {
		t.Errorf("A resource that never resolved should be deletable, got exists %t, %v", o.ResourceExists, err)
	}
}

func TestGarageLifecycle(t *testing.T) {
	ctx := context.Background()
	gc := garagetest.NewClient(t)
	e := &external{garage: gc}

	b, err := gc.CreateBucket(ctx, garagetest.Unique(t, "perm"))
	if err != nil {
		t.Fatal(err)
	}
	keyID := "GK" + garagetest.Unique(t, "")[1:] + garagetest.Unique(t, "")[1:]
	if err := gc.ImportKey(ctx, garage.Key{AccessKeyID: keyID, SecretAccessKey: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Name: "perm"}); err != nil {
		t.Fatal(err)
	}

	cr := &v1alpha1.BucketPermission{Spec: v1alpha1.BucketPermissionSpec{ForProvider: v1alpha1.BucketPermissionParameters{
		BucketID: &b.ID, AccessKeyID: &keyID, Read: true, Write: true,
	}}}
	check := func(when string, exists, upToDate bool, want garage.Permissions) {
		t.Helper()
		o, err := e.Observe(ctx, cr)
		if err != nil || o.ResourceExists != exists || o.ResourceUpToDate != upToDate {
			t.Fatalf("%s: want exists %t, upToDate %t, got %t, %t, %v", when, exists, upToDate, o.ResourceExists, o.ResourceUpToDate, err)
		}
		got, err := gc.GetBucket(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(want, permissionsOf(got, keyID)); diff != "" {
			t.Errorf("%s: permissions in Garage: -want, +got:\n%s", when, diff)
		}
	}

	check("Before Create", false, false, garage.Permissions{})
	if _, err := e.Create(ctx, cr); err != nil {
		t.Fatal(err)
	}
	check("After Create", true, true, garage.Permissions{Read: true, Write: true})

	cr.Spec.ForProvider.Write, cr.Spec.ForProvider.Owner = false, true
	check("After a spec change", true, false, garage.Permissions{Read: true, Write: true})
	if _, err := e.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	check("After Update", true, true, garage.Permissions{Read: true, Owner: true})

	// An existing grant is taken over, and gets its external name.
	meta.SetExternalName(cr, "")
	if o, err := e.Observe(ctx, cr); err != nil || !o.ResourceLateInitialized {
		t.Errorf("Observe should name an existing grant, got lateInit %t, %v", o.ResourceLateInitialized, err)
	}

	for range 2 {
		if _, err := e.Delete(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	check("After Delete", false, false, garage.Permissions{})

	// The key and bucket are often deleted first.
	if err := gc.DeleteKey(ctx, keyID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Delete(ctx, cr); err != nil {
		t.Errorf("Delete after the key is gone: %v", err)
	}
	if err := gc.DeleteBucket(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if o, err := e.Observe(ctx, cr); err != nil || o.ResourceExists {
		t.Errorf("Observe after the bucket is gone: want missing, got %t, %v", o.ResourceExists, err)
	}
}
