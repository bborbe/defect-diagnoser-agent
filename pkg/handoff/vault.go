// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package handoff

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bborbe/errors"
)

const (
	// gatewayInitiatorHeader is the frozen git-rest contract header name. The
	// spelling "Initator" (no second 'i') is deliberate; do not correct it.
	gatewayInitiatorHeader = "X-Gateway-Initator"
	// gatewayInitiatorValue identifies this binary to the git-rest endpoint.
	gatewayInitiatorValue = "defect-diagnoser-agent"
	// vaultRequestTimeout caps a single vault request.
	vaultRequestTimeout = 30 * time.Second
)

// VaultWriter reads and writes vault files through the git-rest HTTP API.
type VaultWriter interface {
	// Exists reports whether path exists in the vault. A 404 is false; any
	// other non-200 response is an error.
	Exists(ctx context.Context, path string) (bool, error)
	// Write creates or replaces path with content.
	Write(ctx context.Context, path string, content []byte) error
}

// gitRestVaultClient implements VaultWriter against the git-rest HTTP API.
type gitRestVaultClient struct {
	baseURL string
	client  *http.Client
}

// NewGitRestVaultClient constructs a VaultWriter against baseURL. An empty
// baseURL yields a client whose operations return a named error.
func NewGitRestVaultClient(baseURL string) VaultWriter {
	return &gitRestVaultClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: vaultRequestTimeout},
	}
}

// Exists reports whether path exists in the vault.
func (c *gitRestVaultClient) Exists(ctx context.Context, path string) (bool, error) {
	if c.baseURL == "" {
		return false, errors.Errorf(ctx, "GIT_REST_URL is required for stage-2 handoff")
	}
	endpoint := c.endpoint(path)
	req, err := c.newRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, errors.Wrapf(ctx, err, "build GET %s", endpoint)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return false, errors.Wrapf(ctx, err, "GET %s", endpoint)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, errors.Errorf(ctx, "GET %s: status %d", endpoint, resp.StatusCode)
	}
}

// Write creates or replaces path with content.
func (c *gitRestVaultClient) Write(ctx context.Context, path string, content []byte) error {
	if c.baseURL == "" {
		return errors.Errorf(ctx, "GIT_REST_URL is required for stage-2 handoff")
	}
	endpoint := c.endpoint(path)
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, content)
	if err != nil {
		return errors.Wrapf(ctx, err, "build POST %s", endpoint)
	}
	req.Header.Set("Content-Type", "text/markdown; charset=utf-8")
	resp, err := c.client.Do(req)
	if err != nil {
		return errors.Wrapf(ctx, err, "POST %s", endpoint)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return errors.Errorf(ctx, "POST %s: status %d", endpoint, resp.StatusCode)
	}
	return nil
}

// endpoint builds <baseURL>/api/v1/files/<encoded path>.
func (c *gitRestVaultClient) endpoint(path string) string {
	return c.baseURL + "/api/v1/files/" + encodeVaultPath(path)
}

// newRequest builds a request with the gateway initiator header set.
func (c *gitRestVaultClient) newRequest(
	ctx context.Context,
	method string,
	endpoint string,
	body []byte,
) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set(gatewayInitiatorHeader, gatewayInitiatorValue)
	return req, nil
}

// encodeVaultPath percent-encodes each '/'-separated segment so spaces become
// %20 and '%' becomes %25, matching agent/scripts/vault-read.sh.
func encodeVaultPath(path string) string {
	segments := strings.Split(path, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}
