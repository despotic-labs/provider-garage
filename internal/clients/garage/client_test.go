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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestClientErrors(t *testing.T) {
	cases := map[string]struct {
		reason   string
		status   int
		body     string
		notFound bool
		exists   bool
	}{
		"NoSuchBucket": {
			reason:   "Garage's own not found error should be recognised.",
			status:   http.StatusNotFound,
			body:     `{"code":"NoSuchBucket","message":"Bucket not found: x"}`,
			notFound: true,
		},
		"NoSuchAccessKey": {
			reason:   "Garage's own not found error should be recognised.",
			status:   http.StatusNotFound,
			body:     `{"code":"NoSuchAccessKey","message":"Access key not found: x"}`,
			notFound: true,
		},
		"PlainNotFound": {
			reason: "A 404 that isn't from Garage must not look like a missing bucket.",
			status: http.StatusNotFound,
			body:   "404 page not found",
		},
		"AliasTaken": {
			reason: "A taken alias should be recognised.",
			status: http.StatusConflict,
			body:   `{"code":"BucketAlreadyExists","message":"Bucket already exists"}`,
			exists: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			_, err := New(srv.URL, "s3cr3t").CreateBucket(context.Background(), "x")
			if err == nil {
				t.Fatalf("\n%s\nwant an error", tc.reason)
			}
			if got := IsNotFound(err); got != tc.notFound {
				t.Errorf("\n%s\nIsNotFound(%v): want %t, got %t", tc.reason, err, tc.notFound, got)
			}
			if got := IsBucketExists(err); got != tc.exists {
				t.Errorf("\n%s\nIsBucketExists(%v): want %t, got %t", tc.reason, err, tc.exists, got)
			}
		})
	}
}

func TestClientRequest(t *testing.T) {
	var auth, uri string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, uri = r.Header.Get("Authorization"), r.RequestURI
		_, _ = io.WriteString(w, `{"accessKeyId":"GK1","secretAccessKey":"shh","name":"n","addedInGarage9":{"a":1}}`)
	}))
	defer srv.Close()

	got, err := New(srv.URL+"/", "s3cr3t").GetKey(context.Background(), "GK1")
	if err != nil {
		t.Fatalf("Unknown response fields should be ignored, got: %v", err)
	}
	if diff := cmp.Diff(&Key{AccessKeyID: "GK1", SecretAccessKey: "shh", Name: "n"}, got); diff != "" {
		t.Errorf("GetKey(...): -want, +got:\n%s", diff)
	}
	if diff := cmp.Diff("Bearer s3cr3t", auth); diff != "" {
		t.Errorf("Authorization header: -want, +got:\n%s", diff)
	}
	if diff := cmp.Diff("/v2/GetKeyInfo?id=GK1&showSecretKey=true", uri); diff != "" {
		t.Errorf("Request URI: -want, +got:\n%s", diff)
	}
}

func TestErrorsHideSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	k := Key{AccessKeyID: "GK1", SecretAccessKey: "key-secret", Name: "n"}

	answered := New(srv.URL, "admin-secret").ImportKey(context.Background(), k)
	srv.Close()
	refused := New(srv.URL, "admin-secret").ImportKey(context.Background(), k)

	for _, err := range []error{answered, refused} {
		if err == nil {
			t.Fatal("want an error")
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("error exposes a secret: %v", err)
		}
	}
}
