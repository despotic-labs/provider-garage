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

// Package garage talks to the Garage admin API v2.
//
// Responses are decoded leniently on purpose: newer Garage versions add fields.
package garage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
)

const (
	requestTimeout  = 30 * time.Second
	maxResponseSize = 8 << 20

	codeNoSuchBucket = "NoSuchBucket"
	codeNoSuchKey    = "NoSuchAccessKey"
	codeBucketExists = "BucketAlreadyExists"
)

// An APIError is an error response from the admin API.
type APIError struct {
	Call    string `json:"-"`
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error describes the failed call. It never includes the request, which may
// hold a secret key.
func (e *APIError) Error() string {
	return fmt.Sprintf("garage %s: HTTP %d %s: %s", e.Call, e.Status, e.Code, e.Message)
}

func newAPIError(call string, status int, body []byte) *APIError {
	e := &APIError{}
	// A proxy in front of Garage may not answer in JSON.
	if err := json.Unmarshal(body, e); err != nil {
		e.Message = "response is not a Garage error"
	}
	e.Call, e.Status = call, status
	return e
}

// IsNotFound is true if Garage reported that the bucket or key doesn't exist.
// A plain 404, for example from a wrong endpoint, is not enough: mistaking it
// for a missing bucket would lead to creating a new one.
func IsNotFound(err error) bool {
	return hasCode(err, codeNoSuchBucket) || hasCode(err, codeNoSuchKey)
}

// IsBucketExists is true if the bucket's global alias is already taken.
func IsBucketExists(err error) bool {
	return hasCode(err, codeBucketExists)
}

func hasCode(err error, code string) bool {
	var e *APIError
	return errors.As(err, &e) && e.Code == code
}

// A Client for the Garage admin API v2.
type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

// New returns a Client for the admin API at the supplied base URL.
func New(endpoint, token string) *Client {
	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"),
		token:    token,
		http:     &http.Client{Timeout: requestTimeout},
	}
}

func (c *Client) get(ctx context.Context, call string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, call, query, nil, out)
}

func (c *Client) post(ctx context.Context, call string, query url.Values, in, out any) error {
	return c.do(ctx, http.MethodPost, call, query, in, out)
}

func (c *Client) do(ctx context.Context, method, call string, query url.Values, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return errors.Wrapf(err, "cannot encode %s request", call)
		}
		body = bytes.NewReader(b)
	}

	u := c.endpoint + "/v2/" + call
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return errors.Wrapf(err, "cannot build %s request", call)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	rsp, err := c.http.Do(req)
	if err != nil {
		return errors.Wrapf(err, "cannot call garage %s", call)
	}
	defer rsp.Body.Close() //nolint:errcheck // Nothing to do about it.

	b, err := io.ReadAll(io.LimitReader(rsp.Body, maxResponseSize))
	if err != nil {
		return errors.Wrapf(err, "cannot read %s response", call)
	}

	if rsp.StatusCode < 200 || rsp.StatusCode > 299 {
		return newAPIError(call, rsp.StatusCode, b)
	}

	if out == nil {
		return nil
	}
	return errors.Wrapf(json.Unmarshal(b, out), "cannot decode %s response", call)
}
