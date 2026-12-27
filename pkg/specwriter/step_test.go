// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	"context"
	stderrors "errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	agentlib "github.com/bborbe/agent"
	delivery "github.com/bborbe/agent/delivery"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/vault/pkg/domain"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

const (
	stepRepo           = "bborbe/foo"
	stepRef            = "abc123def"
	stepDefectID       = "defect-1"
	stepTaskIdentifier = "task-uuid-1"
	stepObservation    = "observed 500s"
	stepFileLine       = "pkg/x/y.go:3"
	stepFilePath       = "pkg/x/y.go"
	stepAllowlist      = "github.com/bborbe/foo"
	stepAssignee       = "defect-spec-agent"
	stepBranch         = "defect-spec/defect-1"
	stepSpecPath       = "specs/in-progress/bug-defect-1.md"
	stepPRURL          = "https://github.com/bborbe/foo/pull/55"
	stepRootCause      = "the handler dereferences a nil pointer"
	stepRecommendedFix = "guard the nil pointer"
	stepEvidence       = "scripts/prometheus-query.sh 'up'\n{\"status\":\"success\"}"
)

var fixedStepTime = time.Date(2026, 12, 27, 1, 2, 3, 0, time.UTC)

type stage2Fields struct {
	defectID           string
	taskIdentifier     string
	ref                string
	phase              string
	status             string
	assignee           string
	observation        string
	includeObservation bool
	verdictBody        string
}

func stepVerdictFields() map[string]string {
	return map[string]string{
		verdict.FieldDefectID:       stepDefectID,
		verdict.FieldService:        "checkout",
		verdict.FieldRepo:           stepRepo,
		verdict.FieldFileLine:       stepFileLine,
		verdict.FieldRootCause:      stepRootCause,
		verdict.FieldRecommendedFix: stepRecommendedFix,
		verdict.FieldEvidence:       stepEvidence,
		verdict.FieldConfidence:     verdict.ConfidenceHigh,
	}
}

func validStage2Fields() stage2Fields {
	return stage2Fields{
		defectID:           stepDefectID,
		taskIdentifier:     stepTaskIdentifier,
		ref:                stepRef,
		phase:              "planning",
		status:             "in_progress",
		assignee:           stepAssignee,
		observation:        stepObservation,
		includeObservation: true,
		verdictBody:        fencedYAML(stepVerdictFields()),
	}
}

func stage2With(mutate func(*stage2Fields)) stage2Fields {
	fields := validStage2Fields()
	mutate(&fields)
	return fields
}

func stage2WithField(key, value string) stage2Fields {
	fields := validStage2Fields()
	verdictFields := stepVerdictFields()
	verdictFields[key] = value
	fields.verdictBody = fencedYAML(verdictFields)
	return fields
}

func (f stage2Fields) content() string {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("task_type: defect-spec\n")
	writeStage2Field(&builder, "phase", f.phase)
	writeStage2Field(&builder, "status", f.status)
	writeStage2Field(&builder, "assignee", f.assignee)
	writeStage2Field(&builder, "defect_id", f.defectID)
	writeStage2Field(&builder, "task_identifier", f.taskIdentifier)
	writeStage2Field(&builder, "ref", f.ref)
	builder.WriteString("title: \"Defect Spec defect-1\"\n")
	builder.WriteString("stage: dev\n")
	builder.WriteString("target_vault: personal\n")
	builder.WriteString("---\n\n")
	if f.includeObservation {
		builder.WriteString("## Observation\n\n")
		builder.WriteString(f.observation)
		builder.WriteString("\n\n")
	}
	if f.verdictBody != "" {
		builder.WriteString("## Verdict\n\n")
		builder.WriteString(f.verdictBody)
	}
	return builder.String()
}

func writeStage2Field(builder *strings.Builder, key, value string) {
	if value == "" {
		return
	}
	builder.WriteString(key)
	builder.WriteString(": ")
	builder.WriteString(strconv.Quote(value))
	builder.WriteString("\n")
}

func stepFiles() map[string][]byte {
	return map[string][]byte{
		fakeFileKey(stepRepo, stepRef, stepFilePath): []byte("line one\nline two\nline three\n"),
	}
}

func newStepAgent(
	client specwriter.GitHubClient,
	allowlist string,
	fixed time.Time,
) *agentlib.Agent {
	clock := libtime.CurrentDateTimeGetterFunc(func() libtime.DateTime {
		return libtime.DateTime(fixed)
	})
	return specwriter.NewAgent(client, specwriter.ParseRepoAllowlist(allowlist), clock)
}

func runStepAgent(
	ctx context.Context,
	agent *agentlib.Agent,
	content, taskPath string,
) (*agentlib.Result, error) {
	ExpectWithOffset(1, os.WriteFile(taskPath, []byte(content), 0o600)).To(Succeed())
	deliverer := delivery.NewFileResultDeliverer(
		delivery.NewPassthroughContentGenerator(),
		taskPath,
	)
	return agent.Run(ctx, domain.TaskPhasePlanning, content, deliverer)
}

func readTask(taskPath string) string {
	data, err := os.ReadFile(taskPath)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return string(data)
}

func parseTaskSections(
	ctx context.Context,
	content string,
) (*agentlib.Markdown, map[string]any) {
	fm, body := delivery.ParseMarkdownFrontmatter(content)
	md, err := agentlib.ParseMarkdown(ctx, body)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return md, fm
}

func fmString(fm map[string]any, key string) string {
	value, _ := fm[key].(string)
	return value
}

func assertCommittedSpec(ctx context.Context, fake *fakeGitHubClient) {
	ExpectWithOffset(1, fake.commitFileCalls).To(Equal(1))
	ExpectWithOffset(1, fake.committedPaths).To(Equal([]string{stepSpecPath}))
	commit := fake.commitCalls[0]
	ExpectWithOffset(1, commit.repo).To(Equal(stepRepo))
	ExpectWithOffset(1, commit.path).To(Equal(stepSpecPath))

	fm, body := delivery.ParseMarkdownFrontmatter(string(commit.content))
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("status", "approved"))
	ExpectWithOffset(1, fm).To(
		HaveKeyWithValue("approved", fixedStepTime.UTC().Format(time.RFC3339)),
	)
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("kind", "bug"))
	ExpectWithOffset(1, fm).NotTo(HaveKey("completed"))
	ExpectWithOffset(1, body).To(ContainSubstring(stepRootCause))
	ExpectWithOffset(1, body).To(ContainSubstring(stepRecommendedFix))

	md, err := agentlib.ParseMarkdown(ctx, body)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	problem, ok := md.FindSection("## Problem")
	ExpectWithOffset(1, ok).To(BeTrue())
	ExpectWithOffset(1, problem.Body).To(ContainSubstring(stepRootCause))
	reproduction, ok := md.FindSection("## Reproduction")
	ExpectWithOffset(1, ok).To(BeTrue())
	ExpectWithOffset(1, reproduction.Body).To(ContainSubstring(stepObservation))
	fix, ok := md.FindSection("## Recommended Fix")
	ExpectWithOffset(1, ok).To(BeTrue())
	ExpectWithOffset(1, fix.Body).To(ContainSubstring(stepRecommendedFix))
}

func assertDraftPR(fake *fakeGitHubClient) {
	ExpectWithOffset(1, fake.createDraftPRCalls).To(Equal(1))
	req := fake.createPRRequests[0]
	ExpectWithOffset(1, req.Draft).To(BeTrue())
	ExpectWithOffset(1, req.Base).To(Equal("master"))
	ExpectWithOffset(1, req.Branch).To(Equal(stepBranch))
	ExpectWithOffset(1, req.Repo).To(Equal(stepRepo))
	ExpectWithOffset(1, req.Body).To(ContainSubstring(stepSpecPath))
	ExpectWithOffset(1, req.Body).To(ContainSubstring("Task: " + stepTaskIdentifier))
}

func assertCompletedTask(ctx context.Context, content string) {
	md, fm := parseTaskSections(ctx, content)
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("status", "completed"))
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("phase", "done"))
	ExpectWithOffset(1, delivery.HasSection(content, "## Failure")).To(BeFalse())
	ExpectWithOffset(1, strings.Count(content, "## Result")).To(Equal(1))
	resultSection, ok := md.FindSection("## Result")
	ExpectWithOffset(1, ok).To(BeTrue())
	ExpectWithOffset(1, resultSection.Body).To(ContainSubstring(stepDefectID))
	ExpectWithOffset(1, resultSection.Body).To(ContainSubstring(stepPRURL))
	ExpectWithOffset(1, resultSection.Body).To(ContainSubstring(stepBranch))
	ExpectWithOffset(1, resultSection.Body).To(ContainSubstring(stepSpecPath))
}

var _ = Describe("stage-2 agent happy path", func() {
	It("writes the spec, opens a draft PR and completes the task", func() {
		ctx := context.Background()
		fake := newFakeGitHubClient()
		fake.files = stepFiles()
		fake.prURL = stepPRURL
		agent := newStepAgent(fake, stepAllowlist, fixedStepTime)
		taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")

		result, err := runStepAgent(ctx, agent, validStage2Fields().content(), taskPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).NotTo(BeNil())
		Expect(result.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(result.NextPhase).To(Equal("done"))

		assertCommittedSpec(ctx, fake)
		assertDraftPR(fake)
		assertCompletedTask(ctx, readTask(taskPath))
	})

	It("removes a stale ## Failure section on success", func() {
		ctx := context.Background()
		fake := newFakeGitHubClient()
		fake.files = stepFiles()
		fake.prURL = stepPRURL
		agent := newStepAgent(fake, stepAllowlist, fixedStepTime)
		taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")
		content := validStage2Fields().content() + "\n## Failure\n\nstale failure\n"

		result, err := runStepAgent(ctx, agent, content, taskPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusDone))
		written := readTask(taskPath)
		Expect(delivery.HasSection(written, "## Failure")).To(BeFalse())
		Expect(delivery.HasSection(written, "## Result")).To(BeTrue())
	})

	It("escalates when BuildSpec fails after a passing preflight", func() {
		ctx := context.Background()
		fake := newFakeGitHubClient()
		fake.files = stepFiles()
		agent := specwriter.NewAgent(fake, specwriter.ParseRepoAllowlist(stepAllowlist), nil)
		taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")

		result, err := runStepAgent(ctx, agent, validStage2Fields().content(), taskPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusNeedsInput))
		Expect(result.Message).To(ContainSubstring("preflight build: clock is required"))
		Expect(fake.findOpenPRCalls).To(Equal(0))
		Expect(fake.defaultBranchCalls).To(Equal(0))
		Expect(fake.ensureBranchCalls).To(Equal(0))
		Expect(fake.commitFileCalls).To(Equal(0))
		Expect(fake.createDraftPRCalls).To(Equal(0))
		assertEscalatedTask(
			ctx,
			readTask(taskPath),
			[]string{"preflight build: clock is required"},
		)
	})
})

type preflightFailureRow struct {
	name         string
	fields       stage2Fields
	allowlist    string
	files        map[string][]byte
	wantContains []string
}

func defaultPreflightRow(
	name string,
	fields stage2Fields,
	want ...string,
) preflightFailureRow {
	return preflightFailureRow{
		name:         name,
		fields:       fields,
		allowlist:    stepAllowlist,
		files:        stepFiles(),
		wantContains: want,
	}
}

func preflightFailureRows() []preflightFailureRow {
	rows := make([]preflightFailureRow, 0, 17)
	rows = append(rows, verdictPreflightFailureRows()...)
	rows = append(rows, taskPreflightFailureRows()...)
	rows = append(rows, fileLinePreflightFailureRows()...)
	return rows
}

func verdictPreflightFailureRows() []preflightFailureRow {
	return []preflightFailureRow{
		defaultPreflightRow(
			"verdict missing",
			stage2With(func(f *stage2Fields) { f.verdictBody = "" }),
			"preflight verdict: verdict section missing",
		),
		defaultPreflightRow(
			"no yaml block",
			stage2With(func(f *stage2Fields) { f.verdictBody = "not a yaml block\n" }),
			"preflight verdict: verdict yaml block missing",
		),
		defaultPreflightRow(
			"unparseable yaml",
			stage2With(func(f *stage2Fields) {
				f.verdictBody = "```yaml\nkey: [unclosed\n```\n"
			}),
			"preflight verdict: verdict yaml does not parse",
		),
		defaultPreflightRow(
			"root_cause empty",
			stage2WithField(verdict.FieldRootCause, ""),
			`preflight verdict: field "root_cause" is missing or empty`,
		),
		defaultPreflightRow(
			"recommended_fix empty",
			stage2WithField(verdict.FieldRecommendedFix, ""),
			`preflight verdict: field "recommended_fix" is missing or empty`,
		),
		defaultPreflightRow(
			"repo empty",
			stage2WithField(verdict.FieldRepo, ""),
			`preflight verdict: field "repo" is missing or empty`,
		),
		defaultPreflightRow(
			"confidence Medium",
			stage2WithField(verdict.FieldConfidence, verdict.ConfidenceMedium),
			"preflight verdict: confidence Medium is below High",
		),
		defaultPreflightRow(
			"confidence Low",
			stage2WithField(verdict.FieldConfidence, verdict.ConfidenceLow),
			"preflight verdict: confidence Low is below High",
		),
	}
}

func taskPreflightFailureRows() []preflightFailureRow {
	notAdmitted := defaultPreflightRow(
		"repo not in allowlist",
		validStage2Fields(),
		`preflight repo allowlist: repo "github.com/bborbe/foo" is not admitted`,
	)
	notAdmitted.allowlist = "github.com/other/repo"
	return []preflightFailureRow{
		defaultPreflightRow(
			"observation missing",
			stage2With(func(f *stage2Fields) { f.includeObservation = false }),
			"preflight observation: ## Observation section missing",
		),
		defaultPreflightRow(
			"observation empty",
			stage2With(func(f *stage2Fields) { f.observation = "" }),
			"preflight observation: ## Observation section is empty",
		),
		defaultPreflightRow(
			"missing defect_id",
			stage2With(func(f *stage2Fields) { f.defectID = "" }),
			"preflight task: defect_id is missing",
		),
		defaultPreflightRow(
			"missing task_identifier",
			stage2With(func(f *stage2Fields) { f.taskIdentifier = "" }),
			"preflight task: task_identifier is missing",
		),
		notAdmitted,
	}
}

func fileLinePreflightFailureRows() []preflightFailureRow {
	fileAbsent := defaultPreflightRow(
		"file absent",
		validStage2Fields(),
		`preflight file:line: "pkg/x/y.go:3" does not resolve at ref abc123def:`,
		"not found: pkg/x/y.go",
	)
	fileAbsent.files = map[string][]byte{}
	return []preflightFailureRow{
		defaultPreflightRow(
			"malformed file:line",
			stage2WithField(verdict.FieldFileLine, "pkg/x.go"),
			`preflight file:line: "pkg/x.go" is not a repo-relative <path>:<positive line>`,
		),
		defaultPreflightRow(
			"ref missing",
			stage2With(func(f *stage2Fields) { f.ref = "" }),
			"preflight file:line: ref is missing",
		),
		fileAbsent,
		defaultPreflightRow(
			"line beyond end",
			stage2WithField(verdict.FieldFileLine, "pkg/x/y.go:999"),
			`preflight file:line: "pkg/x/y.go:999" does not resolve at ref abc123def: `+
				"pkg/x/y.go has 3 lines",
		),
	}
}

func preflightFailureTableArgs() []any {
	rows := preflightFailureRows()
	args := make([]any, 0, len(rows)+1)
	args = append(args, runPreflightFailureRow)
	for _, row := range rows {
		args = append(args, Entry(row.name, row))
	}
	return args
}

func assertEscalatedTask(ctx context.Context, content string, wantContains []string) {
	md, fm := parseTaskSections(ctx, content)
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("status", "in_progress"))
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("phase", "planning"))
	ExpectWithOffset(1, fmString(fm, "assignee")).To(BeEmpty())
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("previous_assignee", stepAssignee))
	ExpectWithOffset(1, strings.Count(content, "## Failure")).To(Equal(1))
	ExpectWithOffset(1, delivery.HasSection(content, "## Result")).To(BeFalse())
	assigneeLine := regexp.MustCompile(`(?m)^assignee: *("")?$`)
	ExpectWithOffset(1, assigneeLine.MatchString(content)).To(BeTrue())
	failure, ok := md.FindSection("## Failure")
	ExpectWithOffset(1, ok).To(BeTrue())
	for _, want := range wantContains {
		ExpectWithOffset(1, failure.Body).To(ContainSubstring(want))
	}
}

func runPreflightFailureRow(row preflightFailureRow) {
	ctx := context.Background()
	fake := newFakeGitHubClient()
	fake.files = row.files
	agent := newStepAgent(fake, row.allowlist, fixedStepTime)
	taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")

	result, err := runStepAgent(ctx, agent, row.fields.content(), taskPath)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	ExpectWithOffset(1, result).NotTo(BeNil())
	ExpectWithOffset(1, result.Status).To(Equal(agentlib.AgentStatusNeedsInput))
	ExpectWithOffset(1, fake.defaultBranchCalls).To(Equal(0))
	ExpectWithOffset(1, fake.ensureBranchCalls).To(Equal(0))
	ExpectWithOffset(1, fake.commitFileCalls).To(Equal(0))
	ExpectWithOffset(1, fake.createDraftPRCalls).To(Equal(0))
	ExpectWithOffset(1, fake.findOpenPRCalls).To(Equal(0))
	assertEscalatedTask(ctx, readTask(taskPath), row.wantContains)
}

var _ = DescribeTable(
	"stage-2 pre-flight failures escalate with no GitHub write",
	preflightFailureTableArgs()...,
)

type writerFailureRow struct {
	name        string
	setup       func(*fakeGitHubClient)
	wantPRCalls int
}

func writerFailureRows() []writerFailureRow {
	return []writerFailureRow{
		{
			name: "default branch error",
			setup: func(f *fakeGitHubClient) {
				f.defaultBranchErr = stderrors.New("default branch boom")
			},
			wantPRCalls: 0,
		},
		{
			name: "ensure branch error",
			setup: func(f *fakeGitHubClient) {
				f.ensureBranchErr = stderrors.New("ensure branch boom")
			},
			wantPRCalls: 0,
		},
		{
			name: "commit file error",
			setup: func(f *fakeGitHubClient) {
				f.commitFileErr = stderrors.New("commit boom")
			},
			wantPRCalls: 0,
		},
		{
			name: "create PR error",
			setup: func(f *fakeGitHubClient) {
				f.createDraftPRErr = stderrors.New("create boom")
			},
			wantPRCalls: 1,
		},
	}
}

func writerFailureTableArgs() []any {
	rows := writerFailureRows()
	args := make([]any, 0, len(rows)+1)
	args = append(args, runWriterFailureRow)
	for _, row := range rows {
		args = append(args, Entry(row.name, row))
	}
	return args
}

func runWriterFailureRow(row writerFailureRow) {
	ctx := context.Background()
	fake := newFakeGitHubClient()
	fake.files = stepFiles()
	fake.prURL = stepPRURL
	row.setup(fake)
	agent := newStepAgent(fake, stepAllowlist, fixedStepTime)
	taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")
	content := validStage2Fields().content()

	_, err := runStepAgent(ctx, agent, content, taskPath)
	ExpectWithOffset(1, err).To(HaveOccurred())
	ExpectWithOffset(1, fake.createDraftPRCalls).To(Equal(row.wantPRCalls))

	written := readTask(taskPath)
	ExpectWithOffset(1, written).To(Equal(content))
	ExpectWithOffset(1, delivery.HasSection(written, "## Result")).To(BeFalse())
	ExpectWithOffset(1, strings.Contains(written, stepPRURL)).To(BeFalse())
	ExpectWithOffset(1, strings.Contains(written, "status: completed")).To(BeFalse())
}

var _ = DescribeTable(
	"stage-2 writer failures leave the task unchanged",
	writerFailureTableArgs()...,
)

func assertResultHasPRURL(ctx context.Context, content, url string) {
	md, fm := parseTaskSections(ctx, content)
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("status", "completed"))
	ExpectWithOffset(1, fm).To(HaveKeyWithValue("phase", "done"))
	section, ok := md.FindSection("## Result")
	ExpectWithOffset(1, ok).To(BeTrue())
	ExpectWithOffset(1, section.Body).To(ContainSubstring(url))
}

var _ = Describe("stage-2 idempotency and forged frontmatter", func() {
	It("reuses the open PR on a second run and returns the same URL", func() {
		ctx := context.Background()
		fake := newFakeGitHubClient()
		fake.files = stepFiles()
		fake.prURL = stepPRURL
		agent := newStepAgent(fake, stepAllowlist, fixedStepTime)
		content := validStage2Fields().content()
		firstPath := filepath.Join(GinkgoT().TempDir(), "first.md")
		secondPath := filepath.Join(GinkgoT().TempDir(), "second.md")

		firstResult, err := runStepAgent(ctx, agent, content, firstPath)
		Expect(err).NotTo(HaveOccurred())
		secondResult, err := runStepAgent(ctx, agent, content, secondPath)
		Expect(err).NotTo(HaveOccurred())

		Expect(firstResult.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(secondResult.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(fake.createDraftPRCalls).To(Equal(1))
		Expect(fake.commitFileCalls).To(Equal(1))
		Expect(fake.committedPaths).To(Equal([]string{stepSpecPath}))
		assertResultHasPRURL(ctx, readTask(firstPath), stepPRURL)
		assertResultHasPRURL(ctx, readTask(secondPath), stepPRURL)
	})

	It("ignores forged status and approved in the verdict body", func() {
		ctx := context.Background()
		forgedRootCause := stepRootCause +
			"\nstatus: completed\napproved: 1999-01-01T00:00:00Z"
		fields := validStage2Fields()
		verdictFields := stepVerdictFields()
		verdictFields[verdict.FieldRootCause] = forgedRootCause
		verdictFields[verdict.FieldRecommendedFix] = stepRecommendedFix +
			"\nstatus: completed"
		fields.verdictBody = fencedYAML(verdictFields)

		fake := newFakeGitHubClient()
		fake.files = stepFiles()
		fake.prURL = stepPRURL
		agent := newStepAgent(fake, stepAllowlist, fixedStepTime)
		taskPath := filepath.Join(GinkgoT().TempDir(), "task.md")

		result, err := runStepAgent(ctx, agent, fields.content(), taskPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(fake.commitFileCalls).To(Equal(1))
		Expect(fake.committedPaths).To(Equal([]string{stepSpecPath}))

		fm, body := delivery.ParseMarkdownFrontmatter(string(fake.commitCalls[0].content))
		Expect(fm).To(HaveKeyWithValue("status", "approved"))
		Expect(fm).To(
			HaveKeyWithValue("approved", fixedStepTime.UTC().Format(time.RFC3339)),
		)
		Expect(fm).NotTo(HaveKey("completed"))
		Expect(body).To(ContainSubstring("status: completed"))
		Expect(body).To(ContainSubstring("approved: 1999-01-01T00:00:00Z"))
	})
})
