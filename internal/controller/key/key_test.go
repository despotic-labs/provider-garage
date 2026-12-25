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
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	v1alpha1 "github.com/despotic-labs/provider-garage/apis/s3/v1alpha1"
	"github.com/despotic-labs/provider-garage/internal/clients/garage"
	"github.com/despotic-labs/provider-garage/internal/clients/garage/garagetest"
)

func newKey(uid string) *v1alpha1.Key {
	return &v1alpha1.Key{
		ObjectMeta: metav1.ObjectMeta{Name: "k", Namespace: "app", UID: types.UID(uid)},
		Spec:       v1alpha1.KeySpec{ForProvider: v1alpha1.KeyParameters{Name: "test"}},
	}
}

func TestNextID(t *testing.T) {
	a := nextID(newKey("a"))
	if diff := cmp.Diff(a, nextID(newKey("a"))); diff != "" {
		t.Errorf("The same resource should always get the same ID: %s", diff)
	}
	if a == nextID(newKey("b")) {
		t.Error("Different resources should get different IDs")
	}

	replaced := newKey("a")
	meta.SetExternalName(replaced, a)
	if a == nextID(replaced) {
		t.Error("A replacement should not reuse the ID of the key it replaces")
	}
}

func TestGarageLifecycle(t *testing.T) {
	ctx := context.Background()
	e := &external{garage: garagetest.NewClient(t)}
	cr := newKey(garagetest.Unique(t, "uid"))

	if o, err := e.Observe(ctx, cr); err != nil || o.ResourceExists {
		t.Fatalf("Observe before Create: want a missing key, got %+v, %v", o.ResourceExists, err)
	}

	c, err := e.Create(ctx, cr)
	if err != nil {
		t.Fatal(err)
	}
	meta.SetExternalCreateSucceeded(cr, time.Now())

	o, err := e.Observe(ctx, cr)
	if err != nil || !o.ResourceExists || !o.ResourceUpToDate || o.ResourceLateInitialized {
		t.Fatalf("Observe after Create: want an up to date key, got exists %t, upToDate %t, lateInit %t, %v", o.ResourceExists, o.ResourceUpToDate, o.ResourceLateInitialized, err)
	}
	if diff := cmp.Diff(c.ConnectionDetails, o.ConnectionDetails); diff != "" {
		t.Error("Observe should return the credentials that Create returned")
	}

	cr.Spec.ForProvider.Name = "renamed"
	if o, err = e.Observe(ctx, cr); err != nil || o.ResourceUpToDate {
		t.Fatalf("Observe after a rename: want a difference, got upToDate %t, %v", o.ResourceUpToDate, err)
	}
	if _, err := e.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if o, err = e.Observe(ctx, cr); err != nil || !o.ResourceUpToDate {
		t.Fatalf("Observe after Update: want an up to date key, got upToDate %t, %v", o.ResourceUpToDate, err)
	}
	if diff := cmp.Diff(c.ConnectionDetails, o.ConnectionDetails); diff != "" {
		t.Error("Renaming a key should not rotate its credentials")
	}

	for range 2 { // The second one finds nothing to delete.
		if _, err := e.Delete(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	if o, err := e.Observe(ctx, cr); err != nil || o.ResourceExists {
		t.Fatalf("Observe after Delete: want a missing key, got %t, %v", o.ResourceExists, err)
	}

	// Garage refuses the deleted ID, so the replacement needs another one.
	old := meta.GetExternalName(cr)
	if _, err := e.Create(ctx, cr); err != nil {
		t.Fatalf("Create after the key was deleted elsewhere: %v", err)
	}
	if meta.GetExternalName(cr) == old {
		t.Error("The replacement key should have a new ID")
	}
	if _, err := e.Delete(ctx, cr); err != nil {
		t.Fatal(err)
	}
}

// The provider may stop after Garage created the key, but before the resource
// was saved.
func TestGarageInterruptedCreate(t *testing.T) {
	ctx := context.Background()
	e := &external{garage: garagetest.NewClient(t)}

	first := newKey(garagetest.Unique(t, "uid"))
	saved := first.DeepCopy()
	c, err := e.Create(ctx, first)
	if err != nil {
		t.Fatal(err)
	}

	for _, deleted := range []bool{false, true} {
		cr := saved.DeepCopy()
		if deleted {
			now := metav1.Now()
			cr.SetDeletionTimestamp(&now)
		}

		o, err := e.Observe(ctx, cr)
		if err != nil || !o.ResourceExists || !o.ResourceLateInitialized {
			t.Fatalf("Observe with deleted=%t should find the key again, got exists %t, lateInit %t, %v", deleted, o.ResourceExists, o.ResourceLateInitialized, err)
		}
		if diff := cmp.Diff(meta.GetExternalName(first), meta.GetExternalName(cr)); diff != "" {
			t.Errorf("Recovered external name: -want, +got:\n%s", diff)
		}
		if diff := cmp.Diff(c.ConnectionDetails, o.ConnectionDetails); diff != "" {
			t.Error("Recovery should return the original credentials")
		}
	}

	if _, err := e.Delete(ctx, first); err != nil {
		t.Fatal(err)
	}
}

func TestGarageAdopt(t *testing.T) {
	ctx := context.Background()
	gc := garagetest.NewClient(t)
	e := &external{garage: gc}

	// A key that some other tool made.
	other := garage.Key{AccessKeyID: nextID(newKey(garagetest.Unique(t, "other"))), SecretAccessKey: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Name: "test"}
	if err := gc.ImportKey(ctx, other); err != nil {
		t.Fatal(err)
	}

	cr := newKey(garagetest.Unique(t, "uid"))
	meta.SetExternalName(cr, other.AccessKeyID)
	o, err := e.Observe(ctx, cr)
	if err != nil || !o.ResourceExists || !o.ResourceUpToDate {
		t.Fatalf("Observe should adopt the key, got exists %t, upToDate %t, %v", o.ResourceExists, o.ResourceUpToDate, err)
	}
	if got := string(o.ConnectionDetails[secretKeySecretAccessKey]); got != other.SecretAccessKey {
		t.Error("Adopting a key should keep its secret")
	}

	if err := gc.DeleteKey(ctx, other.AccessKeyID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Observe(ctx, cr); err == nil {
		t.Error("Adopting a key that doesn't exist should be an error, not a new key")
	}
	now := metav1.Now()
	cr.SetDeletionTimestamp(&now)
	if o, err := e.Observe(ctx, cr); err != nil || o.ResourceExists {
		t.Errorf("A failed adoption should still be deletable, got exists %t, %v", o.ResourceExists, err)
	}
}
