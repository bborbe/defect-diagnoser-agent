// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
)

var _ = DescribeTable("RepoAllowlist",
	func(raw, repo string, want bool) {
		allowlist := specwriter.ParseRepoAllowlist(raw)
		Expect(allowlist.Admits(repo)).To(Equal(want))
	},
	Entry("empty value admits nothing", "", "bborbe/foo", false),
	Entry("whitespace-only value admits nothing", "  ,  ", "bborbe/foo", false),
	Entry("single exact entry admits owner/repo", "github.com/bborbe/foo", "bborbe/foo", true),
	Entry(
		"single exact entry admits the full github.com form",
		"github.com/bborbe/foo",
		"github.com/bborbe/foo",
		true,
	),
	Entry(
		"comma-separated entries with spaces admit each",
		"github.com/bborbe/foo , github.com/bborbe/bar",
		"bborbe/bar",
		true,
	),
	Entry(
		"comma-separated entries with spaces admit the first",
		"github.com/bborbe/foo , github.com/bborbe/bar",
		"bborbe/foo",
		true,
	),
	Entry("a glob entry admits nothing", "github.com/bborbe/*", "bborbe/foo", false),
	Entry("a negation entry admits nothing", "!github.com/bborbe/foo", "bborbe/foo", false),
	Entry(
		"case differences do not match",
		"github.com/bborbe/foo",
		"bborbe/Foo",
		false,
	),
	Entry(
		"a longer path does not admit a prefix repo",
		"github.com/bborbe/foo/extra",
		"bborbe/foo",
		false,
	),
	Entry(
		"an unrelated repo is not admitted",
		"github.com/bborbe/foo",
		"bborbe/bar",
		false,
	),
)

var _ = Describe("ParseRepoAllowlist", func() {
	It("trims entries and drops empties", func() {
		allowlist := specwriter.ParseRepoAllowlist(" github.com/a/b , , github.com/c/d ")
		Expect(allowlist).To(Equal(specwriter.RepoAllowlist{
			"github.com/a/b",
			"github.com/c/d",
		}))
	})
})
