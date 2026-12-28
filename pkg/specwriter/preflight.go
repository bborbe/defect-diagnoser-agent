// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"context"
	"strings"

	agentlib "github.com/bborbe/agent"
	"github.com/bborbe/errors"

	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

const observationHeading = "## Observation"

// RepoReader reads a file from a GitHub repository at a git ref.
type RepoReader interface {
	// FileAtRef returns the file's contents at ref. A missing file returns an error.
	FileAtRef(ctx context.Context, repo, ref, path string) ([]byte, error)
}

// Preflight is the validated input for BuildSpec.
type Preflight struct {
	DefectID       string
	TaskIdentifier string
	Verdict        verdict.Verdict
	Observation    string
}

// RunPreflight applies the three pre-flight checks to the stage-2 task
// markdown. On success it returns the Preflight and a Done decision. On
// failure it returns a NeedsInput decision whose Message names the failed
// check (raw, not yet "> "-prefixed).
func RunPreflight(
	ctx context.Context,
	md *agentlib.Markdown,
	reader RepoReader,
	allowlist RepoAllowlist,
) (*Preflight, verdict.Decision) {
	preflight, decision, failed := checkVerdictAndObservation(ctx, md)
	if failed {
		return nil, decision
	}
	if decision, failed := checkAllowlist(ctx, allowlist, preflight.Verdict); failed {
		return nil, decision
	}
	if decision, failed := checkFileLine(ctx, md, reader, preflight.Verdict); failed {
		return nil, decision
	}
	return preflight, verdict.Decision{Status: agentlib.AgentStatusDone}
}

// checkVerdictAndObservation applies check (a) and the task frontmatter checks.
func checkVerdictAndObservation(
	ctx context.Context,
	md *agentlib.Markdown,
) (*Preflight, verdict.Decision, bool) {
	parsed, err := verdict.ParseVerdict(ctx, md)
	if err != nil {
		return nil, needsInput(ctx, "preflight verdict: %s", err.Error()), true
	}
	// A verdict may write repo as "owner/repo" or "github.com/owner/repo"; the
	// allowlist admits both. Normalize to the bare form so the pre-flight read,
	// the built spec and every GitHub REST path use "owner/repo".
	parsed.Repo = repoSlug(parsed.Repo)
	if decision, failed := checkConfidence(ctx, parsed); failed {
		return nil, decision, true
	}
	if decision, failed := checkRequiredFields(ctx, parsed); failed {
		return nil, decision, true
	}
	observation, decision, failed := checkObservation(ctx, md)
	if failed {
		return nil, decision, true
	}
	defectID, ok := md.Frontmatter.String("defect_id")
	if !ok || strings.TrimSpace(defectID) == "" {
		return nil, needsInput(ctx, "preflight task: defect_id is missing"), true
	}
	taskID, ok := md.Frontmatter.String("task_identifier")
	if !ok || strings.TrimSpace(taskID) == "" {
		return nil, needsInput(ctx, "preflight task: task_identifier is missing"), true
	}
	return &Preflight{
		DefectID:       defectID,
		TaskIdentifier: taskID,
		Verdict:        parsed,
		Observation:    observation,
	}, verdict.Decision{}, false
}

// checkConfidence accepts only a High-confidence verdict.
func checkConfidence(ctx context.Context, parsed verdict.Verdict) (verdict.Decision, bool) {
	switch parsed.Confidence {
	case verdict.ConfidenceHigh:
		return verdict.Decision{}, false
	case verdict.ConfidenceMedium, verdict.ConfidenceLow:
		return needsInput(
			ctx,
			"preflight verdict: confidence %s is below High",
			parsed.Confidence,
		), true
	default:
		return needsInput(
			ctx,
			"preflight verdict: confidence %q is not High",
			parsed.Confidence,
		), true
	}
}

// checkRequiredFields requires non-empty root_cause, recommended_fix and repo.
func checkRequiredFields(ctx context.Context, parsed verdict.Verdict) (verdict.Decision, bool) {
	required := []struct {
		name  string
		value string
	}{
		{verdict.FieldRootCause, parsed.RootCause},
		{verdict.FieldRecommendedFix, parsed.RecommendedFix},
		{verdict.FieldRepo, parsed.Repo},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return needsInput(
				ctx,
				"preflight verdict: field %q is missing or empty",
				field.name,
			), true
		}
	}
	return verdict.Decision{}, false
}

// checkObservation requires a non-empty ## Observation section.
func checkObservation(
	ctx context.Context,
	md *agentlib.Markdown,
) (string, verdict.Decision, bool) {
	section, ok := md.FindSection(observationHeading)
	if !ok {
		return "", needsInput(
			ctx,
			"preflight observation: ## Observation section missing",
		), true
	}
	if strings.TrimSpace(section.Body) == "" {
		return "", needsInput(
			ctx,
			"preflight observation: ## Observation section is empty",
		), true
	}
	return section.Body, verdict.Decision{}, false
}

// checkAllowlist applies check (b): the target repo must be admitted.
func checkAllowlist(
	ctx context.Context,
	allowlist RepoAllowlist,
	parsed verdict.Verdict,
) (verdict.Decision, bool) {
	if allowlist.Admits(parsed.Repo) {
		return verdict.Decision{}, false
	}
	return needsInput(
		ctx,
		"preflight repo allowlist: repo %q is not admitted",
		normalizeRepo(parsed.Repo),
	), true
}

// checkFileLine applies check (c): the cited file and line must resolve at ref.
func checkFileLine(
	ctx context.Context,
	md *agentlib.Markdown,
	reader RepoReader,
	parsed verdict.Verdict,
) (verdict.Decision, bool) {
	path, line, ok := verdict.ParseFileLine(parsed.FileLine)
	if !ok {
		return needsInput(
			ctx,
			"preflight file:line: %q is not a repo-relative <path>:<positive line>",
			parsed.FileLine,
		), true
	}
	ref, ok := md.Frontmatter.String("ref")
	ref = strings.TrimSpace(ref)
	if !ok || ref == "" {
		return needsInput(ctx, "preflight file:line: ref is missing"), true
	}
	content, err := reader.FileAtRef(ctx, parsed.Repo, ref, path)
	if err != nil {
		return needsInput(
			ctx,
			"preflight file:line: %q does not resolve at ref %s: %s",
			parsed.FileLine,
			ref,
			err.Error(),
		), true
	}
	count := lineCount(content)
	if count < line {
		return needsInput(
			ctx,
			"preflight file:line: %q does not resolve at ref %s: %s has %d lines",
			parsed.FileLine,
			ref,
			path,
			count,
		), true
	}
	return verdict.Decision{}, false
}

// needsInput builds a NeedsInput decision with a binary-generated message.
func needsInput(ctx context.Context, format string, args ...interface{}) verdict.Decision {
	return verdict.Decision{
		Status:  agentlib.AgentStatusNeedsInput,
		Message: errors.Errorf(ctx, format, args...).Error(),
	}
}

// lineCount counts \n-separated lines, not counting a single trailing newline
// as an extra line — the line guard's formula.
func lineCount(data []byte) int {
	return len(strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"))
}
