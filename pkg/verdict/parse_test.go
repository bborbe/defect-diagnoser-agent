// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package verdict_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

var _ = Describe("ParseVerdict", func() {
	It("returns the eight fields of a valid verdict", func() {
		ctx := context.Background()
		parsed, err := verdict.ParseVerdict(ctx, canonicalTask(ctx))
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed).To(Equal(verdict.Verdict{
			DefectID:       "defect-1",
			Service:        fixtureService,
			Repo:           fixtureRepo,
			FileLine:       fixtureFile + ":3",
			RootCause:      "the handler dereferences a nil pointer",
			RecommendedFix: "guard the nil pointer",
			Evidence:       canonicalEvidence + "\n",
			Confidence:     verdict.ConfidenceHigh,
		}))
	})

	DescribeTable("returns the pinned error for an unusable verdict section",
		func(content, wantMessage string) {
			ctx := context.Background()
			_, err := verdict.ParseVerdict(ctx, mustParse(ctx, content))
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(Equal(wantMessage))
		},
		Entry("missing section", taskWithoutVerdict(), "verdict section missing"),
		Entry(
			"no yaml block",
			taskContent(canonicalFrontmatter, "no yaml block here\n"),
			"verdict yaml block missing",
		),
		Entry(
			"invalid yaml",
			taskContent(canonicalFrontmatter, "```yaml\nkey: [unclosed\n```\n"),
			"verdict yaml does not parse",
		),
	)
})

var _ = DescribeTable("ParseFileLine",
	func(fileLine, wantPath string, wantLine int, wantOK bool) {
		path, line, ok := verdict.ParseFileLine(fileLine)
		Expect(ok).To(Equal(wantOK))
		Expect(path).To(Equal(wantPath))
		Expect(line).To(Equal(wantLine))
	},
	Entry("accepts a repo-relative path and positive line", "pkg/x/y.go:3", "pkg/x/y.go", 3, true),
	Entry("rejects a path without a line", "pkg/x.go", "", 0, false),
	Entry("rejects line zero", "pkg/x.go:0", "", 0, false),
	Entry("rejects a negative line", "pkg/x.go:-1", "", 0, false),
	Entry("rejects a non-numeric line", "pkg/x.go:abc", "", 0, false),
	Entry("rejects an absolute path", "/abs/x.go:3", "", 0, false),
	Entry("rejects a parent-directory segment", "a/../x.go:3", "", 0, false),
)
