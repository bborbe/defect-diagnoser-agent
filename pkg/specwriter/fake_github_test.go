// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	"context"
	stderrors "errors"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
)

type ensureBranchCall struct {
	repo   string
	base   string
	branch string
}

type commitFileCall struct {
	repo    string
	branch  string
	path    string
	message string
	content []byte
}

// fakeGitHubClient is a hand-written GitHubClient fake. It records every call
// and its arguments, stores open PRs by repo/branch, and returns configurable
// errors.
type fakeGitHubClient struct {
	defaultBranch string
	prURL         string
	files         map[string][]byte
	openPRs       map[string]string

	createDraftPRConflict bool
	conflictExistingURL   string

	defaultBranchErr    error
	ensureBranchErr     error
	commitFileErr       error
	createDraftPRErr    error
	findOpenPRErr       error
	findOpenPRErrOnCall int
	fileAtRefErr        error

	defaultBranchCalls int
	ensureBranchCalls  int
	commitFileCalls    int
	createDraftPRCalls int
	findOpenPRCalls    int
	fileAtRefCalls     int

	defaultBranchRepos   []string
	ensureBranchCallArgs []ensureBranchCall
	commitCalls          []commitFileCall
	createPRRequests     []specwriter.DraftPRRequest
	committedPaths       []string
}

func newFakeGitHubClient() *fakeGitHubClient {
	return &fakeGitHubClient{
		defaultBranch: "master",
		files:         map[string][]byte{},
		openPRs:       map[string]string{},
	}
}

func fakeFileKey(repo, ref, path string) string {
	return repo + "|" + ref + "|" + path
}

func fakePRKey(repo, branch string) string {
	return repo + "|" + branch
}

// FileAtRef implements specwriter.RepoReader.
func (f *fakeGitHubClient) FileAtRef(
	_ context.Context,
	repo, ref, path string,
) ([]byte, error) {
	f.fileAtRefCalls++
	if f.fileAtRefErr != nil {
		return nil, f.fileAtRefErr
	}
	content, ok := f.files[fakeFileKey(repo, ref, path)]
	if !ok {
		return nil, stderrors.New("not found: " + path)
	}
	return content, nil
}

// DefaultBranch implements specwriter.GitHubClient.
func (f *fakeGitHubClient) DefaultBranch(_ context.Context, repo string) (string, error) {
	f.defaultBranchCalls++
	f.defaultBranchRepos = append(f.defaultBranchRepos, repo)
	if f.defaultBranchErr != nil {
		return "", f.defaultBranchErr
	}
	return f.defaultBranch, nil
}

// EnsureBranch implements specwriter.GitHubClient.
func (f *fakeGitHubClient) EnsureBranch(
	_ context.Context,
	repo, base, branch string,
) error {
	f.ensureBranchCalls++
	f.ensureBranchCallArgs = append(
		f.ensureBranchCallArgs,
		ensureBranchCall{repo: repo, base: base, branch: branch},
	)
	return f.ensureBranchErr
}

// CommitFile implements specwriter.GitHubClient.
func (f *fakeGitHubClient) CommitFile(
	_ context.Context,
	repo, branch, path string,
	content []byte,
	message string,
) error {
	f.commitFileCalls++
	f.commitCalls = append(f.commitCalls, commitFileCall{
		repo:    repo,
		branch:  branch,
		path:    path,
		message: message,
		content: append([]byte(nil), content...),
	})
	f.committedPaths = append(f.committedPaths, path)
	return f.commitFileErr
}

// CreateDraftPR implements specwriter.GitHubClient.
func (f *fakeGitHubClient) CreateDraftPR(
	_ context.Context,
	req specwriter.DraftPRRequest,
) (string, error) {
	f.createDraftPRCalls++
	f.createPRRequests = append(f.createPRRequests, req)
	if f.createDraftPRErr != nil {
		return "", f.createDraftPRErr
	}
	if f.createDraftPRConflict {
		return "", &specwriter.PullRequestExistsError{Repo: req.Repo, Branch: req.Branch}
	}
	url := f.prURL
	if url == "" {
		url = "https://github.com/" + req.Repo + "/pull/1"
	}
	f.openPRs[fakePRKey(req.Repo, req.Branch)] = url
	return url, nil
}

// FindOpenPR implements specwriter.GitHubClient.
func (f *fakeGitHubClient) FindOpenPR(
	_ context.Context,
	repo, branch string,
) (string, error) {
	f.findOpenPRCalls++
	if f.findOpenPRErr != nil &&
		(f.findOpenPRErrOnCall == 0 || f.findOpenPRCalls == f.findOpenPRErrOnCall) {
		return "", f.findOpenPRErr
	}
	if f.createDraftPRCalls > 0 && f.conflictExistingURL != "" {
		return f.conflictExistingURL, nil
	}
	return f.openPRs[fakePRKey(repo, branch)], nil
}
