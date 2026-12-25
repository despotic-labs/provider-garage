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
	"net/url"
)

// A Key is an S3 access key.
type Key struct {
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	Name            string `json:"name"`
}

// GetKey returns the key with the supplied access key ID, and its secret.
func (c *Client) GetKey(ctx context.Context, id string) (*Key, error) {
	k := &Key{}
	if err := c.get(ctx, "GetKeyInfo", url.Values{"id": {id}, "showSecretKey": {"true"}}, k); err != nil {
		return nil, err
	}
	return k, nil
}

// ImportKey creates a key with an ID and secret chosen by the caller. Garage
// never accepts the same ID twice, even after the key was deleted.
func (c *Client) ImportKey(ctx context.Context, k Key) error {
	return c.post(ctx, "ImportKey", nil, k, nil)
}

// RenameKey changes the key's display name.
func (c *Client) RenameKey(ctx context.Context, id, name string) error {
	in := struct {
		Name string `json:"name"`
	}{Name: name}
	return c.post(ctx, "UpdateKey", url.Values{"id": {id}}, in, nil)
}

// DeleteKey deletes the key and every permission it has.
func (c *Client) DeleteKey(ctx context.Context, id string) error {
	return c.post(ctx, "DeleteKey", url.Values{"id": {id}}, nil, nil)
}
