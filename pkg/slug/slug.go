// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package slug turns an untrusted defect_id into a path-safe slug.
package slug

import (
	"regexp"
	"strings"
)

// nonAlnumRun matches every maximal run of characters outside [a-z0-9].
var nonAlnumRun = regexp.MustCompile(`[^a-z0-9]+`)

// Slug returns defectID lower-cased with every maximal run of characters
// outside [a-z0-9] collapsed to a single '-'. Leading and trailing hyphens
// are NOT trimmed, so a non-empty defectID always yields a non-empty slug.
// The result contains only [a-z0-9-], so it can never carry '/' or '..' into
// a vault path or a git branch name.
func Slug(defectID string) string {
	return nonAlnumRun.ReplaceAllString(strings.ToLower(defectID), "-")
}
