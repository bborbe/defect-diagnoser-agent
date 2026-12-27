// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"

	"github.com/bborbe/defect-diagnoser-agent/pkg/slug"
	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

const (
	// specPathPrefix is the fixed directory and filename prefix for defect specs.
	specPathPrefix = "specs/in-progress/bug-"
	// branchPrefix is the fixed branch prefix for defect specs.
	branchPrefix = "defect-spec/"
)

// Spec is one approved kind: bug spec ready to be written to a target repo.
type Spec struct {
	Repo           string
	Path           string
	Branch         string
	Title          string
	DefectID       string
	TaskIdentifier string
	Content        []byte
}

// BuildInput is everything BuildSpec needs from the stage-2 task.
type BuildInput struct {
	DefectID       string
	TaskIdentifier string
	Verdict        verdict.Verdict
	Observation    string
}

// SpecPath returns "specs/in-progress/bug-<slug>.md" for defectID.
func SpecPath(defectID string) string {
	return specPathPrefix + slug.Slug(defectID) + ".md"
}

// BranchName returns "defect-spec/<slug>" for defectID.
func BranchName(defectID string) string {
	return branchPrefix + slug.Slug(defectID)
}

// BuildSpec builds the approved kind: bug spec from input and the injected
// clock. The clock supplies the approved instant; it is never read from the
// wall clock inside the builder.
func BuildSpec(
	ctx context.Context,
	input BuildInput,
	clock libtime.CurrentDateTimeGetter,
) (*Spec, error) {
	if err := validateBuildInput(ctx, input); err != nil {
		return nil, err
	}
	if clock == nil {
		return nil, errors.Errorf(ctx, "clock is required")
	}
	path := SpecPath(input.DefectID)
	branch := BranchName(input.DefectID)
	if err := validatePathAndBranch(ctx, path, branch); err != nil {
		return nil, err
	}
	approvedAt := clock.Now().Time().UTC().Format(time.RFC3339)
	return &Spec{
		Repo:           input.Verdict.Repo,
		Path:           path,
		Branch:         branch,
		Title:          "Defect spec " + slug.Slug(input.DefectID),
		DefectID:       input.DefectID,
		TaskIdentifier: input.TaskIdentifier,
		Content:        renderSpecContent(input, approvedAt),
	}, nil
}

// validateBuildInput checks the fields BuildSpec requires before rendering.
func validateBuildInput(ctx context.Context, input BuildInput) error {
	if strings.TrimSpace(input.DefectID) == "" || slug.Slug(input.DefectID) == "" {
		return errors.Errorf(ctx, "defect_id is missing or empty")
	}
	if strings.TrimSpace(input.Verdict.Repo) == "" {
		return errors.Errorf(ctx, "verdict field %q is missing or empty", verdict.FieldRepo)
	}
	if strings.TrimSpace(input.Verdict.RootCause) == "" {
		return errors.Errorf(
			ctx,
			"verdict field %q is missing or empty",
			verdict.FieldRootCause,
		)
	}
	if strings.TrimSpace(input.Verdict.RecommendedFix) == "" {
		return errors.Errorf(
			ctx,
			"verdict field %q is missing or empty",
			verdict.FieldRecommendedFix,
		)
	}
	if strings.TrimSpace(input.Observation) == "" {
		return errors.Errorf(ctx, "observation is missing or empty")
	}
	return nil
}

// validatePathAndBranch rejects a computed path or branch that leaves its
// fixed prefix or carries a parent-directory segment.
func validatePathAndBranch(ctx context.Context, path, branch string) error {
	if !strings.HasPrefix(path, specPathPrefix) || strings.Contains(path, "..") {
		return errors.Errorf(ctx, "spec path %q is unsafe", path)
	}
	if !strings.HasPrefix(branch, branchPrefix) || strings.Contains(branch, "..") {
		return errors.Errorf(ctx, "spec branch %q is unsafe", branch)
	}
	return nil
}

// renderSpecContent renders the spec frontmatter and body. Frontmatter is built
// only from fixed keys and the injected clock; verdict values go only into the
// body sections.
func renderSpecContent(input BuildInput, approvedAt string) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("status: approved\n")
	builder.WriteString("approved: ")
	builder.WriteString(strconv.Quote(approvedAt))
	builder.WriteString("\n")
	builder.WriteString("kind: bug\n")
	builder.WriteString("---\n\n")
	builder.WriteString("## Summary\n\n")
	builder.WriteString("Bug in ")
	builder.WriteString(input.Verdict.Repo)
	builder.WriteString(" at ")
	builder.WriteString(input.Verdict.FileLine)
	builder.WriteString(" (defect ")
	builder.WriteString(input.DefectID)
	builder.WriteString(").\n\n")
	writeBodySection(&builder, "## Problem", input.Verdict.RootCause)
	writeBodySection(&builder, "## Reproduction", input.Observation)
	builder.WriteString("## Recommended Fix\n\n")
	builder.WriteString(input.Verdict.RecommendedFix)
	builder.WriteString("\n")
	return []byte(builder.String())
}

// writeBodySection writes a heading, a blank line and the body verbatim, then
// a blank line before the next section.
func writeBodySection(builder *strings.Builder, heading, body string) {
	builder.WriteString(heading)
	builder.WriteString("\n\n")
	builder.WriteString(body)
	builder.WriteString("\n\n")
}
