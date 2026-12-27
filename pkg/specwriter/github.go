// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import "context"

// Env var names read by the stage-2 role.
const (
	EnvGitHubAppID             = "GITHUB_APP_ID"
	EnvGitHubAppInstallationID = "GITHUB_APP_INSTALLATION_ID"
	EnvGitHubAppPEM            = "GITHUB_APP_PEM"
	EnvRepoAllowlist           = "REPO_ALLOWLIST"
)

// DraftPRRequest is the request to open a draft pull request.
type DraftPRRequest struct {
	Repo   string
	Base   string
	Branch string
	Title  string
	Body   string
	Draft  bool
}

// PullRequestExistsError reports that a pull request for the branch already
// exists (GitHub HTTP 422).
type PullRequestExistsError struct {
	Repo   string
	Branch string
}

// Error implements the error interface.
func (e *PullRequestExistsError) Error() string {
	return "pull request already exists for branch " + e.Branch + " in " + e.Repo
}

// GitHubClient is the GitHub API surface the stage-2 role uses. The real
// implementation is a GitHub App client; tests use a fake.
type GitHubClient interface {
	RepoReader
	// DefaultBranch returns the repo's default branch name.
	DefaultBranch(ctx context.Context, repo string) (string, error)
	// EnsureBranch creates branch from base when it does not exist; a no-op
	// when the branch already exists.
	EnsureBranch(ctx context.Context, repo, base, branch string) error
	// CommitFile commits content at path on branch. It is a no-op when the
	// file at branch already has identical content. The commit payload
	// contains exactly this one path.
	CommitFile(ctx context.Context, repo, branch, path string, content []byte, message string) error
	// CreateDraftPR opens a draft PR from branch to base. A 422 (PR already
	// exists for the branch) returns *PullRequestExistsError.
	CreateDraftPR(ctx context.Context, req DraftPRRequest) (string, error)
	// FindOpenPR returns the URL of an open PR for branch, or "" when none.
	FindOpenPR(ctx context.Context, repo, branch string) (string, error)
}
