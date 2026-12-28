// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package factory_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	agentlib "github.com/bborbe/agent"
	claudelib "github.com/bborbe/agent/claude"
	delivery "github.com/bborbe/agent/delivery"
	healthcheck "github.com/bborbe/agent/healthcheck"
	agentmocks "github.com/bborbe/agent/mocks"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/vault/pkg/domain"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/factory"
	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
)

// fakeSpecGitHubClient is a hand-written specwriter.GitHubClient fake used to
// prove the stage-2 agent makes no GitHub write on a pre-flight failure.
type fakeSpecGitHubClient struct {
	defaultBranchCalls int
	ensureBranchCalls  int
	commitFileCalls    int
	createDraftPRCalls int
	findOpenPRCalls    int
}

func (f *fakeSpecGitHubClient) FileAtRef(
	_ context.Context,
	_, _, _ string,
) ([]byte, error) {
	return nil, nil
}

func (f *fakeSpecGitHubClient) DefaultBranch(
	_ context.Context,
	_ string,
) (string, error) {
	f.defaultBranchCalls++
	return "master", nil
}

func (f *fakeSpecGitHubClient) EnsureBranch(
	_ context.Context,
	_, _, _ string,
) error {
	f.ensureBranchCalls++
	return nil
}

func (f *fakeSpecGitHubClient) CommitFile(
	_ context.Context,
	_, _, _ string,
	_ []byte,
	_ string,
) error {
	f.commitFileCalls++
	return nil
}

func (f *fakeSpecGitHubClient) CreateDraftPR(
	_ context.Context,
	_ specwriter.DraftPRRequest,
) (string, error) {
	f.createDraftPRCalls++
	return "https://github.com/bborbe/foo/pull/1", nil
}

func (f *fakeSpecGitHubClient) FindOpenPR(
	_ context.Context,
	_, _ string,
) (string, error) {
	f.findOpenPRCalls++
	return "", nil
}

const dispatchTask = `---
task_type: defect-diagnose
phase: planning
status: in_progress
assignee: defect-diagnoser-agent
defect_id: defect-1
trigger_count: 1
max_triggers: 3
---

## Observation

the checkout service returns 500s
`

// doneResult builds a ClaudeResult whose raw text is a done envelope carrying
// output as the section body.
func doneResult(output string) *claudelib.ClaudeResult {
	blob, err := json.Marshal(map[string]string{"status": "done", "output": output})
	Expect(err).NotTo(HaveOccurred())
	return &claudelib.ClaudeResult{Result: string(blob)}
}

var _ = Describe("defect-diagnose dispatch", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("routes TaskTypeDefectDiagnose to a non-nil diagnoser", func() {
		provider := factory.CreateAgentProvider(
			claudelib.ClaudeConfigDir(""),
			claudelib.AgentDir(GinkgoT().TempDir()),
			claudelib.AllowedTools{},
			claudelib.ClaudeModel("sonnet"),
			map[string]string{},
			map[string]string{},
			map[string]string{},
			libtime.NewCurrentDateTime(),
		)
		agent, err := provider.Get(ctx, factory.TaskTypeDefectDiagnose)
		Expect(err).NotTo(HaveOccurred())
		Expect(agent).NotTo(BeNil())
	})

	It("routes healthcheck and oauth-probe to the same liveness agent", func() {
		provider := factory.CreateAgentProvider(
			claudelib.ClaudeConfigDir(""),
			claudelib.AgentDir(GinkgoT().TempDir()),
			claudelib.AllowedTools{},
			claudelib.ClaudeModel("sonnet"),
			map[string]string{},
			map[string]string{},
			map[string]string{},
			libtime.NewCurrentDateTime(),
		)
		healthcheckAgent, err := provider.Get(ctx, agentlib.TaskTypeHealthcheck)
		Expect(err).NotTo(HaveOccurred())
		Expect(healthcheckAgent).NotTo(BeNil())
		oauthProbeAgent, err := provider.Get(ctx, agentlib.TaskTypeOAuthProbe)
		Expect(err).NotTo(HaveOccurred())
		Expect(oauthProbeAgent).To(BeIdenticalTo(healthcheckAgent))
	})

	It("rejects the retired llm task type", func() {
		provider := factory.CreateAgentProvider(
			claudelib.ClaudeConfigDir(""),
			claudelib.AgentDir(GinkgoT().TempDir()),
			claudelib.AllowedTools{},
			claudelib.ClaudeModel("sonnet"),
			map[string]string{},
			map[string]string{},
			map[string]string{},
			libtime.NewCurrentDateTime(),
		)
		_, err := provider.Get(ctx, agentlib.TaskType("llm"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("unknown task_type"))
	})

	It("keeps the defect-diagnose constant inside the TaskType contract", func() {
		Expect(factory.TaskTypeDefectDiagnose.Validate(ctx)).To(Succeed())
	})

	It("routes TaskTypeDefectSpec to a non-nil spec agent", func() {
		provider := factory.CreateAgentProvider(
			claudelib.ClaudeConfigDir(""),
			claudelib.AgentDir(GinkgoT().TempDir()),
			claudelib.AllowedTools{},
			claudelib.ClaudeModel("sonnet"),
			map[string]string{},
			map[string]string{},
			map[string]string{},
			libtime.NewCurrentDateTime(),
		)
		agent, err := provider.Get(ctx, factory.TaskTypeDefectSpec)
		Expect(err).NotTo(HaveOccurred())
		Expect(agent).NotTo(BeNil())
	})

	It("keeps the defect-spec constant inside the TaskType contract", func() {
		Expect(factory.TaskTypeDefectSpec.Validate(ctx)).To(Succeed())
	})

	It("runs the spec agent without invoking any Claude runner", func() {
		fakeClient := &fakeSpecGitHubClient{}
		fakeRunner := &agentmocks.ClaudeRunner{}
		agent := specwriter.NewAgent(
			fakeClient,
			specwriter.ParseRepoAllowlist(""),
			libtime.NewCurrentDateTime(),
		)
		task := "---\n" +
			"task_type: defect-spec\n" +
			"phase: planning\n" +
			"status: in_progress\n" +
			"assignee: defect-spec-agent\n" +
			"defect_id: defect-1\n" +
			"task_identifier: task-uuid-1\n" +
			"ref: abc123\n" +
			"---\n\n" +
			"## Observation\n\nobserved\n"

		result, err := agent.Run(
			ctx,
			domain.TaskPhasePlanning,
			task,
			delivery.NewNoopResultDeliverer(),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).NotTo(BeNil())
		Expect(result.Status).To(Equal(agentlib.AgentStatusNeedsInput))
		Expect(fakeClient.defaultBranchCalls).To(Equal(0))
		Expect(fakeClient.ensureBranchCalls).To(Equal(0))
		Expect(fakeClient.commitFileCalls).To(Equal(0))
		Expect(fakeClient.createDraftPRCalls).To(Equal(0))
		Expect(fakeClient.findOpenPRCalls).To(Equal(0))
		Expect(fakeRunner.RunCallCount()).To(Equal(0))
	})

	It("builds a diagnoser whose planning prompt names the clone script", func() {
		tmp := GinkgoT().TempDir()
		fakeRunner := &agentmocks.ClaudeRunner{}
		fakeRunner.RunReturns(doneResult("## Plan\n\nservice: checkout\n"), nil)
		envContext := map[string]string{"service_repo.checkout": "bborbe/foo"}
		writer := newFakeVaultWriter()
		agent := factory.CreateAgentFromRunner(
			fakeRunner,
			claudelib.AgentDir(tmp),
			envContext,
			writer,
		)
		Expect(agent).NotTo(BeNil())

		taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")
		Expect(os.WriteFile(taskPath, []byte(dispatchTask), 0o600)).To(Succeed())

		_, err := agent.Run(
			ctx,
			domain.TaskPhasePlanning,
			dispatchTask,
			factory.CreateFileResultDeliverer(taskPath),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(fakeRunner.RunCallCount()).To(BeNumerically(">=", 1))
		_, prompt := fakeRunner.RunArgsForCall(0)
		Expect(prompt).To(ContainSubstring("scripts/repo-clone.sh"))
		Expect(writer.writeCalls).To(Equal(0))
	})

	It("builds a liveness agent whose prompt carries none of the diagnoser instructions", func() {
		fakeRunner := &agentmocks.ClaudeRunner{}
		fakeRunner.RunReturns(&claudelib.ClaudeResult{Result: "ok"}, nil)
		liveness := healthcheck.NewAgent(healthcheck.NewClaudeStep(fakeRunner))

		_, err := liveness.Run(
			ctx,
			domain.TaskPhasePlanning,
			dispatchTask,
			&agentmocks.AgentResultDeliverer{},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(fakeRunner.RunCallCount()).To(Equal(1))
		_, prompt := fakeRunner.RunArgsForCall(0)
		for _, forbidden := range []string{
			"scripts/repo-clone.sh",
			"scripts/vault-read.sh",
			"scripts/prometheus-query.sh",
			"## Verdict",
		} {
			Expect(strings.Contains(prompt, forbidden)).To(BeFalse(),
				"liveness prompt must not contain %q", forbidden)
		}
	})
})
