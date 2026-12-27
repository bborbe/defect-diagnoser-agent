// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package handoff writes the stage-2 defect-spec task when a stage-1
// defect-diagnose task completes with a High-confidence verdict.
package handoff

import (
	"context"

	agentlib "github.com/bborbe/agent"
	"github.com/bborbe/errors"

	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

// WriteStage2 builds the stage-2 task from md and writes it through writer.
// It is a no-op when the derived path already exists.
func WriteStage2(ctx context.Context, md *agentlib.Markdown, writer VaultWriter) error {
	task, err := BuildTask(ctx, md)
	if err != nil {
		return errors.Wrapf(ctx, err, "build stage-2 task")
	}
	path, err := TaskPath(task.DefectID)
	if err != nil {
		return errors.Wrapf(ctx, err, "derive stage-2 task path")
	}
	exists, err := writer.Exists(ctx, path)
	if err != nil {
		return errors.Wrapf(ctx, err, "check stage-2 task %s", path)
	}
	if exists {
		return nil
	}
	if err := writer.Write(ctx, path, RenderTask(task)); err != nil {
		return errors.Wrapf(ctx, err, "write stage-2 task %s", path)
	}
	return nil
}

// handoffStep wraps the verdict-wrapped ai_review step so the stage-2 task is
// written before a successful completion is delivered.
type handoffStep struct {
	inner  agentlib.Step
	writer VaultWriter
}

// NewStep wraps inner (the verdict-wrapped ai_review step) so that, when
// inner reports Done with NextPhase "done", the stage-2 task is written
// before the result is delivered. A handoff failure returns Status failed
// with a "> "-prefixed message; the stage-1 task is not completed.
func NewStep(inner agentlib.Step, writer VaultWriter) agentlib.Step {
	return &handoffStep{inner: inner, writer: writer}
}

// Name delegates to the inner step.
func (s *handoffStep) Name() string { return s.inner.Name() }

// ShouldRun delegates to the inner step.
func (s *handoffStep) ShouldRun(ctx context.Context, md *agentlib.Markdown) (bool, error) {
	return s.inner.ShouldRun(ctx, md)
}

// Run implements agentlib.Step.
func (s *handoffStep) Run(
	ctx context.Context,
	md *agentlib.Markdown,
) (*agentlib.Result, error) {
	result, err := s.inner.Run(ctx, md)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "%s run", s.inner.Name())
	}
	if result == nil {
		return nil, nil
	}
	if result.Status != agentlib.AgentStatusDone || result.NextPhase != "done" {
		return result, nil
	}
	if err := WriteStage2(ctx, md, s.writer); err != nil {
		return &agentlib.Result{
			Status:  agentlib.AgentStatusFailed,
			Message: verdict.PrefixMessage("stage-2 handoff failed: " + err.Error()),
		}, nil
	}
	return result, nil
}
