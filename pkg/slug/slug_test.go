// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package slug_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/slug"
)

var _ = DescribeTable("Slug",
	func(input, expected string) {
		actual := slug.Slug(input)
		Expect(actual).To(Equal(expected))
		Expect(strings.Contains(actual, "/")).To(BeFalse(), "slug must not contain '/'")
		Expect(strings.Contains(actual, "..")).To(BeFalse(), "slug must not contain '..'")
	},
	Entry("keeps an already-safe id", "defect-1", "defect-1"),
	Entry("lower-cases and collapses underscore", "Defect_1", "defect-1"),
	Entry("lower-cases all caps", "ABC", "abc"),
	Entry("collapses a run of hyphens", "a---b", "a-b"),
	Entry("neutralises path traversal", "../a/b", "-a-b"),
	Entry("collapses a slash", "a/b", "a-b"),
	Entry("turns punctuation into a single hyphen", "!!!", "-"),
	Entry("empty input yields empty slug", "", ""),
)
