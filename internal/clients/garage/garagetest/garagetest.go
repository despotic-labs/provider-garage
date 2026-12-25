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

// Package garagetest connects tests to a real Garage.
package garagetest

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/despotic-labs/provider-garage/internal/clients/garage"
)

// NewClient returns a client for the Garage that hack/test-garage.sh started,
// and skips the test when there is none.
func NewClient(t *testing.T) *garage.Client {
	t.Helper()

	endpoint := os.Getenv("GARAGE_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("GARAGE_TEST_ENDPOINT is not set, run make test-garage")
	}
	return garage.New(endpoint, os.Getenv("GARAGE_TEST_TOKEN"))
}

// Unique returns the prefix followed by a random suffix.
func Unique(t *testing.T, prefix string) string {
	t.Helper()

	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return prefix + "-" + hex.EncodeToString(b)
}
