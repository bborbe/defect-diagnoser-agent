// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package handoff_test

import (
	"context"
	"strings"

	agentlib "github.com/bborbe/agent"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/handoff"
)

const stage1Doc = "---\n" +
	"task_type: defect-diagnose\n" +
	"phase: done\n" +
	"status: completed\n" +
	"assignee: defect-diagnoser-agent\n" +
	"defect_id: defect-1\n" +
	"stage: dev\n" +
	"target_vault: personal\n" +
	"title: \"Checkout: 500s\"\n" +
	"task_identifier: 11111111-1111-5111-8111-111111111111\n" +
	"---\n\n" +
	"## Observation\n\n" +
	"the checkout service returns 500s\n\n" +
	"## Plan\n\n" +
	"service: checkout\n" +
	"repo: bborbe/foo\n" +
	"head_sha: abc123\n\n" +
	"## Verdict\n\n" +
	"```yaml\n" +
	"defect_id: defect-1\n" +
	"confidence: High\n" +
	"```\n"

// parseDoc parses markdown through the framework parser.
func parseDoc(content string) *agentlib.Markdown {
	md, err := agentlib.ParseMarkdown(context.Background(), content)
	Expect(err).NotTo(HaveOccurred())
	return md
}

// fmString reads a string frontmatter field, returning "" when absent.
func fmString(md *agentlib.Markdown, key string) string {
	value, _ := md.Frontmatter.String(key)
	return value
}

// stage1Written renders md as the framework writes the stage-1 task to disk.
func stage1Written(md *agentlib.Markdown) string {
	out, err := md.Marshal(context.Background())
	Expect(err).NotTo(HaveOccurred())
	return out
}

// noTitleDoc returns stage1Doc without its title frontmatter line.
func noTitleDoc() string {
	return strings.Replace(stage1Doc, "title: \"Checkout: 500s\"\n", "", 1)
}

var _ = Describe("TaskIdentifier", func() {
	It("is deterministic and depends on defect-spec:<defect_id>", func() {
		Expect(handoff.TaskIdentifier("defect-1")).To(Equal(handoff.TaskIdentifier("defect-1")))
		Expect(handoff.TaskIdentifier("defect-1")).NotTo(Equal(handoff.TaskIdentifier("defect-2")))
		namespace := uuid.MustParse("8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88")
		expected := uuid.NewSHA1(namespace, []byte("defect-spec:defect-1")).String()
		Expect(handoff.TaskIdentifier("defect-1")).To(Equal(expected))
	})

	It("pins the namespace constant and yields a UUID version 5", func() {
		Expect(handoff.TaskIdentifierNamespace).To(Equal("8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88"))
		parsed, err := uuid.Parse(handoff.TaskIdentifier("defect-1"))
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.Version()).To(Equal(uuid.Version(5)))
	})
})

var _ = Describe("TaskPath", func() {
	DescribeTable("derives a safe vault path",
		func(defectID, expected string) {
			path, err := handoff.TaskPath(defectID)
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal(expected))
			Expect(strings.HasPrefix(path, "25 Tasks/")).To(BeTrue())
			Expect(strings.Count(path, "/")).To(Equal(1))
			Expect(strings.Contains(path, "..")).To(BeFalse())
		},
		Entry("plain id", "defect-1", "25 Tasks/Defect Spec defect-1.md"),
		Entry("traversal id", "../evil", "25 Tasks/Defect Spec -evil.md"),
		Entry("slash id", "a/b", "25 Tasks/Defect Spec a-b.md"),
	)

	It("errors on an empty defect id", func() {
		_, err := handoff.TaskPath("")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("defect_id"))
	})
})

var _ = Describe("BuildTask and RenderTask", func() {
	It("copies the stage-1 fields and sections byte-for-byte", func() {
		md := parseDoc(stage1Doc)
		task, err := handoff.BuildTask(context.Background(), md)
		Expect(err).NotTo(HaveOccurred())
		Expect(task.DefectID).To(Equal("defect-1"))
		Expect(task.Stage).To(Equal("dev"))
		Expect(task.TargetVault).To(Equal("personal"))
		Expect(task.Ref).To(Equal("abc123"))
		Expect(task.TaskIdentifier).To(Equal(handoff.TaskIdentifier("defect-1")))
		Expect(task.Title).To(Equal("Checkout: 500s"))
		Expect(task.SourceTitle).To(Equal("Checkout: 500s"))
		Expect(task.SourceTaskIdentifier).To(
			Equal("11111111-1111-5111-8111-111111111111"),
		)

		rendered := string(handoff.RenderTask(task))
		Expect(rendered).To(ContainSubstring(`title: "Checkout: 500s"`))
		Expect(rendered).To(ContainSubstring("# Progress"))
		Expect(rendered).To(ContainSubstring("Checkout: 500s"))
		Expect(rendered).To(
			ContainSubstring("11111111-1111-5111-8111-111111111111"),
		)

		parsed := parseDoc(rendered)
		Expect(fmString(parsed, "task_type")).To(Equal("defect-spec"))
		Expect(fmString(parsed, "assignee")).To(Equal("defect-spec-agent"))
		Expect(fmString(parsed, "phase")).To(Equal("planning"))
		Expect(fmString(parsed, "status")).To(Equal("in_progress"))
		Expect(fmString(parsed, "defect_id")).To(Equal("defect-1"))
		Expect(fmString(parsed, "stage")).To(Equal("dev"))
		Expect(fmString(parsed, "target_vault")).To(Equal("personal"))
		Expect(fmString(parsed, "ref")).To(Equal("abc123"))
		Expect(fmString(parsed, "task_identifier")).To(
			Equal(handoff.TaskIdentifier("defect-1")),
		)
		Expect(fmString(parsed, "title")).To(Equal("Checkout: 500s"))

		sourceParsed := parseDoc(stage1Written(md))
		sourceObservation, _ := sourceParsed.FindSection("## Observation")
		renderedObservation, _ := parsed.FindSection("## Observation")
		Expect(renderedObservation.Heading).To(Equal("## Observation"))
		Expect(renderedObservation.Body).To(Equal(sourceObservation.Body))
		sourceVerdict, _ := sourceParsed.FindSection("## Verdict")
		renderedVerdict, _ := parsed.FindSection("## Verdict")
		Expect(renderedVerdict.Heading).To(Equal("## Verdict"))
		Expect(renderedVerdict.Body).To(Equal(sourceVerdict.Body))
	})

	It("falls back to a slugged title when the stage-1 title is absent", func() {
		md := parseDoc(noTitleDoc())
		task, err := handoff.BuildTask(context.Background(), md)
		Expect(err).NotTo(HaveOccurred())
		Expect(task.Title).To(Equal("Defect Spec defect-1"))
		Expect(task.SourceTitle).To(Equal("defect-1"))
	})

	It("keeps an untrusted defect id out of the slug and path", func() {
		doc := strings.Replace(noTitleDoc(), "defect_id: defect-1\n", "defect_id: \"../evil\"\n", 1)
		md := parseDoc(doc)
		task, err := handoff.BuildTask(context.Background(), md)
		Expect(err).NotTo(HaveOccurred())
		Expect(task.Title).To(Equal("Defect Spec -evil"))
		Expect(strings.Contains(task.Title, "/")).To(BeFalse())
		Expect(strings.Contains(task.Title, "..")).To(BeFalse())
		path, err := handoff.TaskPath(task.DefectID)
		Expect(err).NotTo(HaveOccurred())
		Expect(strings.Contains(path, "..")).To(BeFalse())
		Expect(strings.Count(path, "/")).To(Equal(1))
		Expect(string(handoff.RenderTask(task))).To(ContainSubstring(`title: "Defect Spec -evil"`))
	})
})

var _ = DescribeTable("BuildTask error paths",
	func(doc, expected string) {
		_, err := handoff.BuildTask(context.Background(), parseDoc(doc))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(expected))
	},
	Entry("missing defect_id",
		strings.Replace(stage1Doc, "defect_id: defect-1\n", "", 1), "defect_id"),
	Entry(
		"missing Observation",
		strings.Replace(
			stage1Doc,
			"## Observation\n\nthe checkout service returns 500s\n\n",
			"",
			1,
		),
		"## Observation",
	),
	Entry("empty Observation",
		strings.Replace(stage1Doc, "the checkout service returns 500s", "   ", 1),
		"## Observation"),
	Entry("missing Verdict",
		stage1Doc[:strings.Index(stage1Doc, "## Verdict")], "## Verdict"),
	Entry("empty Verdict",
		stage1Doc[:strings.Index(stage1Doc, "## Verdict")+len("## Verdict")]+"\n",
		"## Verdict"),
	Entry("missing Plan head_sha",
		strings.Replace(stage1Doc, "head_sha: abc123\n", "", 1), "## Plan head_sha"),
)
