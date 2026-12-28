// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package specwriter builds the stage-2 approved defect spec and runs the
// deterministic pre-flight checks that gate emission.
package specwriter

import (
	"slices"
	"strings"
)

// githubPrefix is the canonical host prefix for repository identifiers.
const githubPrefix = "github.com/"

// RepoAllowlist is the comma-separated list of exact github.com/owner/repo
// entries admitted for emission.
type RepoAllowlist []string

// ParseRepoAllowlist parses the REPO_ALLOWLIST value: comma-separated exact
// "github.com/owner/repo" entries. Whitespace around entries is trimmed and
// empty entries are dropped. An unset or empty value yields an empty
// allowlist that admits nothing.
func ParseRepoAllowlist(raw string) RepoAllowlist {
	var entries RepoAllowlist
	for _, entry := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		entries = append(entries, trimmed)
	}
	return entries
}

// Admits reports whether repo ("owner/repo", or already "github.com/owner/repo")
// is admitted by exact match. No globs, no negations; matching is case-sensitive.
func (a RepoAllowlist) Admits(repo string) bool {
	return slices.Contains(a, normalizeRepo(repo))
}

// normalizeRepo prefixes repo with github.com/ when it does not already carry
// that host prefix.
func normalizeRepo(repo string) string {
	if strings.HasPrefix(repo, githubPrefix) {
		return repo
	}
	return githubPrefix + repo
}
