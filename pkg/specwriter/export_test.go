// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"net/http"

	libtime "github.com/bborbe/time"
)

// NewGitHubAppClientForTest exposes the base-URL, HTTP-client and clock seams
// to the external test package. Test-only; not compiled into production.
func NewGitHubAppClientForTest(
	env map[string]string,
	baseURL string,
	httpClient *http.Client,
	currentDateTime libtime.CurrentDateTimeGetter,
) GitHubClient {
	return newGitHubAppClient(env, baseURL, httpClient, currentDateTime)
}
