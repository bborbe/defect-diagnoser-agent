// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"context"

	"github.com/bborbe/errors"
)

// Writer emits a spec as a draft pull request in its target repo.
type Writer interface {
	// WriteSpec creates the branch when absent, commits the spec file, and
	// opens a draft PR to the repo's default branch. It returns the PR URL.
	WriteSpec(ctx context.Context, spec *Spec) (string, error)
}

// NewWriter constructs the spec writer from a GitHub client.
func NewWriter(client GitHubClient) Writer {
	return &specWriter{client: client}
}

type specWriter struct {
	client GitHubClient
}

// WriteSpec implements Writer. It is idempotent: an open PR for the branch is
// reused without touching the branch, the file or the PR again.
func (w *specWriter) WriteSpec(ctx context.Context, spec *Spec) (string, error) {
	url, err := w.client.FindOpenPR(ctx, spec.Repo, spec.Branch)
	if err != nil {
		return "", errors.Wrapf(ctx, err, "find open pull request for %s", spec.Branch)
	}
	if url != "" {
		return url, nil
	}
	base, err := w.client.DefaultBranch(ctx, spec.Repo)
	if err != nil {
		return "", errors.Wrapf(ctx, err, "default branch for %s", spec.Repo)
	}
	if err := w.client.EnsureBranch(ctx, spec.Repo, base, spec.Branch); err != nil {
		return "", errors.Wrapf(ctx, err, "ensure branch %s", spec.Branch)
	}
	if err := w.client.CommitFile(
		ctx,
		spec.Repo,
		spec.Branch,
		spec.Path,
		spec.Content,
		"Add defect spec for "+spec.DefectID,
	); err != nil {
		return "", errors.Wrapf(ctx, err, "commit spec %s", spec.Path)
	}
	url, err = w.client.CreateDraftPR(ctx, DraftPRRequest{
		Repo:   spec.Repo,
		Base:   base,
		Branch: spec.Branch,
		Title:  spec.Title,
		Body:   prBody(spec),
		Draft:  true,
	})
	if err != nil {
		return w.handleCreateError(ctx, spec, err)
	}
	return url, nil
}

// handleCreateError maps a 422 (PR already exists) to a lookup of the existing
// open PR; any other error is returned as-is.
func (w *specWriter) handleCreateError(
	ctx context.Context,
	spec *Spec,
	createErr error,
) (string, error) {
	var exists *PullRequestExistsError
	if !errors.As(createErr, &exists) {
		return "", errors.Wrapf(ctx, createErr, "create draft pull request for %s", spec.Branch)
	}
	url, err := w.client.FindOpenPR(ctx, spec.Repo, spec.Branch)
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"find open pull request for %s after conflict",
			spec.Branch,
		)
	}
	if url == "" {
		return "", errors.Errorf(
			ctx,
			"pull request for %s exists but no open PR was found",
			spec.Branch,
		)
	}
	return url, nil
}

// prBody renders the pinned draft PR body.
func prBody(spec *Spec) string {
	return "Draft defect spec for " + spec.DefectID + ".\n\n" +
		"Spec: " + spec.Path + "\n" +
		"Task: " + spec.TaskIdentifier
}
