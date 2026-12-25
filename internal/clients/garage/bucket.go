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

// A Bucket as described by the admin API.
type Bucket struct {
	ID             string          `json:"id"`
	GlobalAliases  []string        `json:"globalAliases"`
	WebsiteAccess  bool            `json:"websiteAccess"`
	WebsiteConfig  *WebsiteConfig  `json:"websiteConfig"`
	LifecycleRules []LifecycleRule `json:"lifecycleRules"`
	Quotas         Quotas          `json:"quotas"`
	Keys           []BucketKey     `json:"keys"`
}

// WebsiteConfig is a bucket's website configuration.
type WebsiteConfig struct {
	IndexDocument string  `json:"indexDocument"`
	ErrorDocument *string `json:"errorDocument"`
}

// Quotas of a bucket. Garage reads null as unlimited.
type Quotas struct {
	MaxSize    *int64 `json:"maxSize"`
	MaxObjects *int64 `json:"maxObjects"`
}

// A BucketKey is a key with permissions on a bucket.
type BucketKey struct {
	AccessKeyID string      `json:"accessKeyId"`
	Permissions Permissions `json:"permissions"`
}

// Permissions of a key on a bucket.
type Permissions struct {
	Read  bool `json:"read"`
	Write bool `json:"write"`
	Owner bool `json:"owner"`
}

// Any is true if at least one permission is set.
func (p Permissions) Any() bool {
	return p.Read || p.Write || p.Owner
}

// A LifecycleRule in the S3 shape the admin API uses.
type LifecycleRule struct {
	ID         string               `json:"ID,omitempty"`
	Status     string               `json:"Status"`
	Filter     *LifecycleFilter     `json:"Filter,omitempty"`
	Expiration *LifecycleExpiration `json:"Expiration,omitempty"`
	Abort      *LifecycleAbort      `json:"AbortIncompleteMultipartUpload,omitempty"`
}

// LifecycleFilter selects the objects a rule applies to. This provider only
// sets Prefix. The other fields are read so that a filter changed elsewhere is
// seen as a difference.
type LifecycleFilter struct {
	Prefix                *string          `json:"Prefix,omitempty"`
	And                   *LifecycleFilter `json:"And,omitempty"`
	ObjectSizeGreaterThan *int64           `json:"ObjectSizeGreaterThan,omitempty"`
	ObjectSizeLessThan    *int64           `json:"ObjectSizeLessThan,omitempty"`
}

// LifecycleExpiration deletes objects. This provider only sets Days.
type LifecycleExpiration struct {
	Days *int64  `json:"Days,omitempty"`
	Date *string `json:"Date,omitempty"`
}

// LifecycleAbort aborts unfinished multipart uploads.
type LifecycleAbort struct {
	DaysAfterInitiation int64 `json:"DaysAfterInitiation"`
}

// WebsiteAccess is the desired website configuration of a bucket.
type WebsiteAccess struct {
	Enabled       bool    `json:"enabled"`
	IndexDocument *string `json:"indexDocument,omitempty"`
	ErrorDocument *string `json:"errorDocument,omitempty"`
}

// BucketSettings are the settings UpdateBucket replaces. LifecycleRules must
// not be nil: Garage reads null as "leave unchanged".
type BucketSettings struct {
	Quotas         Quotas          `json:"quotas"`
	WebsiteAccess  WebsiteAccess   `json:"websiteAccess"`
	LifecycleRules []LifecycleRule `json:"lifecycleRules"`
}

type aliasRequest struct {
	BucketID    string `json:"bucketId"`
	GlobalAlias string `json:"globalAlias"`
}

type permissionRequest struct {
	BucketID    string      `json:"bucketId"`
	AccessKeyID string      `json:"accessKeyId"`
	Permissions Permissions `json:"permissions"`
}

// GetBucket returns the bucket with the supplied ID.
func (c *Client) GetBucket(ctx context.Context, id string) (*Bucket, error) {
	b := &Bucket{}
	if err := c.get(ctx, "GetBucketInfo", url.Values{"id": {id}}, b); err != nil {
		return nil, err
	}
	return b, nil
}

// CreateBucket creates a bucket. It fails if the global alias is taken.
func (c *Client) CreateBucket(ctx context.Context, globalAlias string) (*Bucket, error) {
	in := struct {
		GlobalAlias string `json:"globalAlias"`
	}{GlobalAlias: globalAlias}

	b := &Bucket{}
	if err := c.post(ctx, "CreateBucket", nil, in, b); err != nil {
		return nil, err
	}
	return b, nil
}

// UpdateBucket replaces the bucket's settings.
func (c *Client) UpdateBucket(ctx context.Context, id string, s BucketSettings) error {
	return c.post(ctx, "UpdateBucket", url.Values{"id": {id}}, s, nil)
}

// AddBucketAlias adds a global alias to the bucket.
func (c *Client) AddBucketAlias(ctx context.Context, id, globalAlias string) error {
	return c.post(ctx, "AddBucketAlias", nil, aliasRequest{BucketID: id, GlobalAlias: globalAlias}, nil)
}

// DeleteBucket deletes the bucket. Garage refuses if it still holds objects.
func (c *Client) DeleteBucket(ctx context.Context, id string) error {
	return c.post(ctx, "DeleteBucket", url.Values{"id": {id}}, nil, nil)
}

// AllowBucketKey grants the permissions that are true and leaves the others.
func (c *Client) AllowBucketKey(ctx context.Context, bucketID, accessKeyID string, p Permissions) error {
	return c.post(ctx, "AllowBucketKey", nil, permissionRequest{BucketID: bucketID, AccessKeyID: accessKeyID, Permissions: p}, nil)
}

// DenyBucketKey revokes the permissions that are true and leaves the others.
func (c *Client) DenyBucketKey(ctx context.Context, bucketID, accessKeyID string, p Permissions) error {
	return c.post(ctx, "DenyBucketKey", nil, permissionRequest{BucketID: bucketID, AccessKeyID: accessKeyID, Permissions: p}, nil)
}
