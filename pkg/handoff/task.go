// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package handoff

import (
	"context"
	stderrors "errors"
	"strconv"
	"strings"

	agentlib "github.com/bborbe/agent"
	"github.com/bborbe/errors"
	"github.com/google/uuid"

	"github.com/bborbe/defect-diagnoser-agent/pkg/slug"
)

const (
	// TaskIdentifierNamespace is the fixed UUID5 namespace for stage-2 task
	// identifiers. It is a package constant, never generated per run.
	TaskIdentifierNamespace = "8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88"
	// taskIdentifierSeedPrefix namespaces the UUID5 input per stage-2 defect.
	taskIdentifierSeedPrefix = "defect-spec:"
	// taskPathPrefix is the vault directory and filename prefix for stage-2 tasks.
	taskPathPrefix = "25 Tasks/Defect Spec "
)

// errEmptyDefectID is returned by TaskPath when the defect id is empty.
var errEmptyDefectID = stderrors.New("defect_id is required for stage-2 task path")

// taskIdentifierNamespace is TaskIdentifierNamespace parsed once at init.
var taskIdentifierNamespace = uuid.MustParse(TaskIdentifierNamespace)

// TaskIdentifier returns the deterministic UUID5 over TaskIdentifierNamespace
// and the string "defect-spec:<defectID>".
func TaskIdentifier(defectID string) string {
	return uuid.NewSHA1(
		taskIdentifierNamespace,
		[]byte(taskIdentifierSeedPrefix+defectID),
	).String()
}

// TaskPath returns the vault-relative path "25 Tasks/Defect Spec <slug>.md".
// It returns an error when defectID is empty.
func TaskPath(defectID string) (string, error) {
	if strings.TrimSpace(defectID) == "" {
		return "", errEmptyDefectID
	}
	return taskPathPrefix + slug.Slug(defectID) + ".md", nil
}

// Task is the stage-2 task document built from a completed stage-1 task.
type Task struct {
	DefectID             string
	Stage                string
	TargetVault          string
	Ref                  string
	TaskIdentifier       string
	Title                string
	ObservationBody      string
	VerdictBody          string
	SourceTitle          string
	SourceTaskIdentifier string
}

// BuildTask reads the stage-1 task markdown and builds the stage-2 task.
// It errors when the stage-1 task lacks defect_id, ## Observation (or it is
// empty), ## Verdict (or it is empty), or a ## Plan head_sha.
func BuildTask(ctx context.Context, md *agentlib.Markdown) (Task, error) {
	defectID, ok := md.Frontmatter.String("defect_id")
	if !ok || strings.TrimSpace(defectID) == "" {
		return Task{}, errors.Errorf(ctx, "stage-1 task has no defect_id")
	}
	observation, err := requireSection(ctx, md, "## Observation")
	if err != nil {
		return Task{}, err
	}
	verdictBody, err := requireSection(ctx, md, "## Verdict")
	if err != nil {
		return Task{}, err
	}
	ref, err := planHeadSHA(ctx, md)
	if err != nil {
		return Task{}, err
	}
	stage, _ := md.Frontmatter.String("stage")
	targetVault, _ := md.Frontmatter.String("target_vault")
	stage1Title, _ := md.Frontmatter.String("title")
	title := stage1Title
	if strings.TrimSpace(title) == "" {
		title = "Defect Spec " + slug.Slug(defectID)
	}
	sourceTitle := stage1Title
	if strings.TrimSpace(sourceTitle) == "" {
		sourceTitle = defectID
	}
	sourceTitle = newlineReplacer.Replace(sourceTitle)
	sourceTaskIdentifier, _ := md.Frontmatter.String("task_identifier")
	return Task{
		DefectID:             defectID,
		Stage:                stage,
		TargetVault:          targetVault,
		Ref:                  ref,
		TaskIdentifier:       TaskIdentifier(defectID),
		Title:                title,
		ObservationBody:      observation,
		VerdictBody:          verdictBody,
		SourceTitle:          sourceTitle,
		SourceTaskIdentifier: sourceTaskIdentifier,
	}, nil
}

// newlineReplacer collapses newlines so the # Progress line stays one line.
var newlineReplacer = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// requireSection returns the non-empty body of heading or an error naming it.
func requireSection(
	ctx context.Context,
	md *agentlib.Markdown,
	heading string,
) (string, error) {
	section, ok := md.FindSection(heading)
	if !ok || strings.TrimSpace(section.Body) == "" {
		return "", errors.Errorf(ctx, "stage-1 task has no %s", heading)
	}
	return section.Body, nil
}

// planHeadSHA extracts the head_sha value from the ## Plan section body.
func planHeadSHA(ctx context.Context, md *agentlib.Markdown) (string, error) {
	section, ok := md.FindSection("## Plan")
	if ok {
		for _, line := range strings.Split(section.Body, "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "head_sha:") {
				continue
			}
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, "head_sha:"))
			value = stripQuotes(value)
			if value != "" {
				return value, nil
			}
		}
	}
	return "", errors.Errorf(ctx, "stage-1 task has no ## Plan head_sha")
}

// stripQuotes removes one pair of matching surrounding double or single quotes.
func stripQuotes(value string) string {
	if len(value) < 2 {
		return value
	}
	first, last := value[0], value[len(value)-1]
	if first == last && (first == '"' || first == '\'') {
		return value[1 : len(value)-1]
	}
	return value
}

// RenderTask renders the stage-2 task markdown: YAML frontmatter in the
// pinned order with the title double-quoted, the two copied sections
// byte-for-byte, then the # Progress line.
func RenderTask(task Task) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	writeQuotedField(&builder, "task_type", "defect-spec")
	writeQuotedField(&builder, "assignee", "defect-spec-agent")
	writeQuotedField(&builder, "phase", "planning")
	writeQuotedField(&builder, "status", "in_progress")
	writeQuotedField(&builder, "defect_id", task.DefectID)
	if task.Stage != "" {
		writeQuotedField(&builder, "stage", task.Stage)
	}
	if task.TargetVault != "" {
		writeQuotedField(&builder, "target_vault", task.TargetVault)
	}
	writeQuotedField(&builder, "ref", task.Ref)
	writeQuotedField(&builder, "task_identifier", task.TaskIdentifier)
	writeQuotedField(&builder, "title", task.Title)
	builder.WriteString("---\n\n")
	writeSection(&builder, "## Observation", task.ObservationBody)
	writeSection(&builder, "## Verdict", task.VerdictBody)
	builder.WriteString("# Progress\n\n")
	builder.WriteString("- Created from ")
	builder.WriteString(strconv.Quote(task.SourceTitle))
	builder.WriteString(" (")
	builder.WriteString(task.SourceTaskIdentifier)
	builder.WriteString(")\n")
	return []byte(builder.String())
}

// writeSection writes heading, a blank line, the body verbatim and one blank
// line before the next heading.
func writeSection(builder *strings.Builder, heading, body string) {
	builder.WriteString(heading)
	builder.WriteString("\n\n")
	builder.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		builder.WriteString("\n")
	}
	builder.WriteString("\n")
}

// writeQuotedField writes one frontmatter line with a YAML double-quoted value.
func writeQuotedField(builder *strings.Builder, key, value string) {
	builder.WriteString(key)
	builder.WriteString(": ")
	builder.WriteString(strconv.Quote(value))
	builder.WriteString("\n")
}
