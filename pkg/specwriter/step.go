// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"context"
	"strings"

	agentlib "github.com/bborbe/agent"
	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/vault/pkg/domain"

	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

const (
	stepName       = "defect-spec"
	failureHeading = "## Failure"
	resultHeading  = "## Result"
)

// NewAgent builds the deterministic stage-2 agent. It registers one phase
// (planning) with one step and runs no Claude runner.
func NewAgent(
	client GitHubClient,
	allowlist RepoAllowlist,
	clock libtime.CurrentDateTimeGetter,
) *agentlib.Agent {
	return agentlib.NewAgent(agentlib.NewPhase(
		domain.TaskPhasePlanning,
		&specStep{client: client, allowlist: allowlist, clock: clock},
	))
}

type specStep struct {
	client    GitHubClient
	allowlist RepoAllowlist
	clock     libtime.CurrentDateTimeGetter
}

// Name implements agentlib.Step.
func (s *specStep) Name() string { return stepName }

// ShouldRun always runs: a re-run must reach the writer so idempotent reuse
// can return the existing PR URL.
func (s *specStep) ShouldRun(_ context.Context, _ *agentlib.Markdown) (bool, error) {
	return true, nil
}

// Run implements agentlib.Step.
func (s *specStep) Run(
	ctx context.Context,
	md *agentlib.Markdown,
) (*agentlib.Result, error) {
	preflight, decision := RunPreflight(ctx, md, s.client, s.allowlist)
	if decision.Status != agentlib.AgentStatusDone {
		return &agentlib.Result{
			Status:  decision.Status,
			Message: verdict.PrefixMessage(decision.Message),
		}, nil
	}
	spec, err := BuildSpec(ctx, BuildInput{
		DefectID:       preflight.DefectID,
		TaskIdentifier: preflight.TaskIdentifier,
		Verdict:        preflight.Verdict,
		Observation:    preflight.Observation,
	}, s.clock)
	if err != nil {
		return &agentlib.Result{
			Status:  agentlib.AgentStatusNeedsInput,
			Message: verdict.PrefixMessage("preflight build: " + err.Error()),
		}, nil
	}
	url, err := NewWriter(s.client).WriteSpec(ctx, spec)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "write spec")
	}
	removeFailureSections(md)
	md.ReplaceSection(agentlib.Section{Heading: resultHeading, Body: resultBody(spec, url)})
	return &agentlib.Result{
		Status:    agentlib.AgentStatusDone,
		NextPhase: string(domain.TaskPhaseDone),
	}, nil
}

// removeFailureSections drops every stale ## Failure section.
func removeFailureSections(md *agentlib.Markdown) {
	kept := make([]agentlib.Section, 0, len(md.Sections))
	for _, section := range md.Sections {
		if section.Heading == failureHeading {
			continue
		}
		kept = append(kept, section)
	}
	md.Sections = kept
}

// resultBody renders the pinned ## Result body.
func resultBody(spec *Spec, url string) string {
	var builder strings.Builder
	builder.WriteString("- **Defect:** ")
	builder.WriteString(spec.DefectID)
	builder.WriteString("\n- **PR:** ")
	builder.WriteString(url)
	builder.WriteString("\n- **Branch:** ")
	builder.WriteString(spec.Branch)
	builder.WriteString("\n- **Spec:** ")
	builder.WriteString(spec.Path)
	return builder.String()
}
