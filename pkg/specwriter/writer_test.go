// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	"context"
	stderrors "errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
)

const writerPRURL = "https://github.com/bborbe/foo/pull/42"

func writerSpec() *specwriter.Spec {
	return &specwriter.Spec{
		Repo:           "bborbe/foo",
		Path:           "specs/in-progress/bug-defect-1.md",
		Branch:         "defect-spec/defect-1",
		Title:          "Defect spec defect-1",
		DefectID:       "defect-1",
		TaskIdentifier: "task-uuid-1",
		Content:        []byte("---\nstatus: approved\n---\n\nbody\n"),
	}
}

var _ = Describe("Writer", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("creates branch, commits one file and opens a draft PR", func() {
		fake := newFakeGitHubClient()
		fake.prURL = writerPRURL
		spec := writerSpec()

		url, err := specwriter.NewWriter(fake).WriteSpec(ctx, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(url).To(Equal(writerPRURL))

		Expect(fake.findOpenPRCalls).To(Equal(1))
		Expect(fake.defaultBranchCalls).To(Equal(1))
		Expect(fake.defaultBranchRepos).To(Equal([]string{spec.Repo}))
		Expect(fake.ensureBranchCalls).To(Equal(1))
		Expect(fake.ensureBranchCallArgs[0]).To(Equal(ensureBranchCall{
			repo: spec.Repo, base: "master", branch: spec.Branch,
		}))
		Expect(fake.commitFileCalls).To(Equal(1))
		commit := fake.commitCalls[0]
		Expect(commit.repo).To(Equal(spec.Repo))
		Expect(commit.branch).To(Equal(spec.Branch))
		Expect(commit.path).To(Equal(spec.Path))
		Expect(commit.content).To(Equal(spec.Content))
		Expect(commit.message).To(Equal("Add defect spec for defect-1"))
		Expect(fake.committedPaths).To(Equal([]string{spec.Path}))

		Expect(fake.createDraftPRCalls).To(Equal(1))
		req := fake.createPRRequests[0]
		Expect(req.Draft).To(BeTrue())
		Expect(req.Base).To(Equal("master"))
		Expect(req.Branch).To(Equal(spec.Branch))
		Expect(req.Repo).To(Equal(spec.Repo))
		Expect(req.Title).To(Equal(spec.Title))
		Expect(req.Body).To(Equal(
			"Draft defect spec for defect-1.\n\n" +
				"Spec: specs/in-progress/bug-defect-1.md\n" +
				"Task: task-uuid-1",
		))
	})

	It("reuses the open PR on a second run without new writes", func() {
		fake := newFakeGitHubClient()
		fake.prURL = writerPRURL
		spec := writerSpec()
		writer := specwriter.NewWriter(fake)

		first, err := writer.WriteSpec(ctx, spec)
		Expect(err).NotTo(HaveOccurred())
		second, err := writer.WriteSpec(ctx, spec)
		Expect(err).NotTo(HaveOccurred())

		Expect(first).To(Equal(writerPRURL))
		Expect(second).To(Equal(writerPRURL))
		Expect(fake.findOpenPRCalls).To(Equal(2))
		Expect(fake.createDraftPRCalls).To(Equal(1))
		Expect(fake.commitFileCalls).To(Equal(1))
		Expect(fake.ensureBranchCalls).To(Equal(1))
	})

	It("reuses the existing PR when create returns 422", func() {
		fake := newFakeGitHubClient()
		fake.createDraftPRConflict = true
		fake.conflictExistingURL = "https://github.com/bborbe/foo/pull/9"

		url, err := specwriter.NewWriter(fake).WriteSpec(ctx, writerSpec())
		Expect(err).NotTo(HaveOccurred())
		Expect(url).To(Equal(fake.conflictExistingURL))
		Expect(fake.createDraftPRCalls).To(Equal(1))
		Expect(fake.findOpenPRCalls).To(Equal(2))
		Expect(fake.commitFileCalls).To(Equal(1))
	})

	DescribeTable("returns GitHub client errors",
		func(setup func(*fakeGitHubClient), wantSubstring string, wantPRCalls int) {
			fake := newFakeGitHubClient()
			setup(fake)
			url, err := specwriter.NewWriter(fake).WriteSpec(ctx, writerSpec())
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(wantSubstring))
			Expect(url).To(BeEmpty())
			Expect(fake.createDraftPRCalls).To(Equal(wantPRCalls))
		},
		Entry(
			"find open PR error",
			func(f *fakeGitHubClient) { f.findOpenPRErr = stderrors.New("find boom") },
			"find boom",
			0,
		),
		Entry(
			"default branch error",
			func(f *fakeGitHubClient) { f.defaultBranchErr = stderrors.New("branch boom") },
			"branch boom",
			0,
		),
		Entry(
			"ensure branch error",
			func(f *fakeGitHubClient) { f.ensureBranchErr = stderrors.New("ensure boom") },
			"ensure boom",
			0,
		),
		Entry(
			"commit file error",
			func(f *fakeGitHubClient) { f.commitFileErr = stderrors.New("commit boom") },
			"commit boom",
			0,
		),
		Entry(
			"create PR error",
			func(f *fakeGitHubClient) { f.createDraftPRErr = stderrors.New("create boom") },
			"create boom",
			1,
		),
		Entry(
			"422 without an open PR",
			func(f *fakeGitHubClient) { f.createDraftPRConflict = true },
			"exists but no open PR was found",
			1,
		),
		Entry(
			"422 then find open PR error",
			func(f *fakeGitHubClient) {
				f.createDraftPRConflict = true
				f.findOpenPRErr = stderrors.New("lookup boom")
				f.findOpenPRErrOnCall = 2
			},
			"lookup boom",
			1,
		),
	)
})
