// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	"context"
	stderrors "errors"
	"strconv"
	"strings"

	agentlib "github.com/bborbe/agent"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
	"github.com/bborbe/defect-diagnoser-agent/pkg/verdict"
)

const (
	preflightRepo        = "bborbe/foo"
	preflightRef         = "abc123def"
	preflightDefectID    = "defect-1"
	preflightTaskID      = "task-uuid-1"
	preflightObservation = "observed 500s"
	preflightFileLine    = "pkg/x/y.go:3"
	preflightFilePath    = "pkg/x/y.go"
	preflightAllowlist   = "github.com/bborbe/foo"
)

// fakeRepoReader is a hand-written RepoReader fake keyed by repo/ref/path.
type fakeRepoReader struct {
	files    map[string][]byte
	calls    int
	lastRepo string
	lastRef  string
	lastPath string
}

// FileAtRef records the call and returns the fixture content or an error.
func (f *fakeRepoReader) FileAtRef(
	_ context.Context,
	repo, ref, path string,
) ([]byte, error) {
	f.calls++
	f.lastRepo = repo
	f.lastRef = ref
	f.lastPath = path
	content, ok := f.files[repo+"/"+ref+"/"+path]
	if !ok {
		return nil, stderrors.New("not found: " + path)
	}
	return content, nil
}

// preflightFixture describes one stage-2 task markdown document.
type preflightFixture struct {
	defectID           string
	ref                string
	taskIdentifier     string
	observation        string
	includeObservation bool
	verdictBody        string
}

// content renders the stage-2 task markdown.
func (f preflightFixture) content() string {
	var builder strings.Builder
	builder.WriteString("---\n")
	writeFixtureField(&builder, "defect_id", f.defectID)
	writeFixtureField(&builder, "ref", f.ref)
	writeFixtureField(&builder, "task_identifier", f.taskIdentifier)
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

// writeFixtureField writes one quoted frontmatter field, omitting empty values.
func writeFixtureField(builder *strings.Builder, key, value string) {
	if value == "" {
		return
	}
	builder.WriteString(key)
	builder.WriteString(": ")
	builder.WriteString(strconv.Quote(value))
	builder.WriteString("\n")
}

// preflightFields returns the canonical valid verdict fields.
func preflightFields() map[string]string {
	return map[string]string{
		verdict.FieldDefectID:       preflightDefectID,
		verdict.FieldService:        "checkout",
		verdict.FieldRepo:           preflightRepo,
		verdict.FieldFileLine:       preflightFileLine,
		verdict.FieldRootCause:      "the handler dereferences a nil pointer",
		verdict.FieldRecommendedFix: "guard the nil pointer",
		verdict.FieldEvidence:       "scripts/prometheus-query.sh 'up'\n{\"status\":\"success\"}",
		verdict.FieldConfidence:     verdict.ConfidenceHigh,
	}
}

// fencedYAML renders the fields as a fenced yaml block with quoted scalars.
func fencedYAML(values map[string]string) string {
	var builder strings.Builder
	builder.WriteString("```yaml\n")
	for _, key := range verdict.VerdictFieldOrder {
		value, ok := values[key]
		if !ok {
			continue
		}
		builder.WriteString(key)
		builder.WriteString(": ")
		builder.WriteString(strconv.Quote(value))
		builder.WriteString("\n")
	}
	builder.WriteString("```\n")
	return builder.String()
}

// validPreflightFixture returns the canonical valid stage-2 task.
func validPreflightFixture() preflightFixture {
	return preflightFixture{
		defectID:           preflightDefectID,
		ref:                preflightRef,
		taskIdentifier:     preflightTaskID,
		observation:        preflightObservation,
		includeObservation: true,
		verdictBody:        fencedYAML(preflightFields()),
	}
}

// fixtureWithVerdictBody replaces the verdict section body.
func fixtureWithVerdictBody(body string) preflightFixture {
	fixture := validPreflightFixture()
	fixture.verdictBody = body
	return fixture
}

// fixtureWithField replaces one verdict field's value.
func fixtureWithField(key, value string) preflightFixture {
	fixture := validPreflightFixture()
	fields := preflightFields()
	fields[key] = value
	fixture.verdictBody = fencedYAML(fields)
	return fixture
}

// fixtureMutated applies mutate to a fresh valid fixture.
func fixtureMutated(mutate func(*preflightFixture)) preflightFixture {
	fixture := validPreflightFixture()
	mutate(&fixture)
	return fixture
}

// defaultPreflightFiles returns the fake reader content for the canonical file.
func defaultPreflightFiles() map[string][]byte {
	return map[string][]byte{
		preflightRepo + "/" + preflightRef + "/" + preflightFilePath: []byte(
			"line one\nline two\nline three\n",
		),
	}
}

// expectedPreflightVerdict returns the parsed canonical verdict.
func expectedPreflightVerdict() verdict.Verdict {
	return verdict.Verdict{
		DefectID:       preflightDefectID,
		Service:        "checkout",
		Repo:           preflightRepo,
		FileLine:       preflightFileLine,
		RootCause:      "the handler dereferences a nil pointer",
		RecommendedFix: "guard the nil pointer",
		Evidence:       "scripts/prometheus-query.sh 'up'\n{\"status\":\"success\"}",
		Confidence:     verdict.ConfidenceHigh,
	}
}

// preflightCase is one row of the pre-flight table.
type preflightCase struct {
	name         string
	fixture      preflightFixture
	allowlistRaw string
	files        map[string][]byte
	wantStatus   agentlib.AgentStatus
	wantContains []string
	wantCalls    int
}

// basePreflightCase returns a failing row with canonical defaults.
func basePreflightCase(name string) preflightCase {
	return preflightCase{
		name:         name,
		fixture:      validPreflightFixture(),
		allowlistRaw: preflightAllowlist,
		files:        defaultPreflightFiles(),
		wantStatus:   agentlib.AgentStatusNeedsInput,
	}
}

// appendFailure adds a failing row whose fixture and expected messages are set.
func appendFailure(
	rows []preflightCase,
	name string,
	fixture preflightFixture,
	want ...string,
) []preflightCase {
	row := basePreflightCase(name)
	row.fixture = fixture
	row.wantContains = want
	return append(rows, row)
}

// preReaderCases returns every check (a)/(b) failure that precedes the reader.
func preReaderCases() []preflightCase {
	rows := verdictFailureCases()
	rows = append(rows, taskFailureCases()...)
	return rows
}

// verdictFailureCases returns the verdict parsing and confidence rows.
func verdictFailureCases() []preflightCase {
	rows := []preflightCase{}
	rows = appendFailure(
		rows,
		"missing verdict section",
		fixtureWithVerdictBody(""),
		"preflight verdict: verdict section missing",
	)
	rows = appendFailure(
		rows,
		"no yaml block",
		fixtureWithVerdictBody("not a yaml block\n"),
		"preflight verdict: verdict yaml block missing",
	)
	rows = appendFailure(
		rows,
		"unparseable yaml",
		fixtureWithVerdictBody("```yaml\nkey: [unclosed\n```\n"),
		"preflight verdict: verdict yaml does not parse",
	)
	rows = appendFailure(
		rows,
		"root_cause empty",
		fixtureWithField(verdict.FieldRootCause, ""),
		`preflight verdict: field "root_cause" is missing or empty`,
	)
	rows = appendFailure(
		rows,
		"recommended_fix empty",
		fixtureWithField(verdict.FieldRecommendedFix, ""),
		`preflight verdict: field "recommended_fix" is missing or empty`,
	)
	rows = appendFailure(
		rows,
		"repo empty",
		fixtureWithField(verdict.FieldRepo, ""),
		`preflight verdict: field "repo" is missing or empty`,
	)
	rows = appendFailure(
		rows,
		"confidence Medium",
		fixtureWithField(verdict.FieldConfidence, verdict.ConfidenceMedium),
		"preflight verdict: confidence Medium is below High",
	)
	rows = appendFailure(
		rows,
		"confidence Low",
		fixtureWithField(verdict.FieldConfidence, verdict.ConfidenceLow),
		"preflight verdict: confidence Low is below High",
	)
	rows = appendFailure(
		rows,
		"confidence other than High",
		fixtureWithField(verdict.FieldConfidence, "Certain"),
		`preflight verdict: confidence "Certain" is not High`,
	)
	return rows
}

// taskFailureCases returns the observation, frontmatter and allowlist rows.
func taskFailureCases() []preflightCase {
	rows := []preflightCase{}
	rows = appendFailure(
		rows,
		"observation missing",
		fixtureMutated(func(f *preflightFixture) { f.includeObservation = false }),
		"preflight observation: ## Observation section missing",
	)
	rows = appendFailure(
		rows,
		"observation empty",
		fixtureMutated(func(f *preflightFixture) { f.observation = "" }),
		"preflight observation: ## Observation section is empty",
	)
	rows = appendFailure(
		rows,
		"defect_id missing",
		fixtureMutated(func(f *preflightFixture) { f.defectID = "" }),
		"preflight task: defect_id is missing",
	)
	rows = appendFailure(
		rows,
		"task_identifier missing",
		fixtureMutated(func(f *preflightFixture) { f.taskIdentifier = "" }),
		"preflight task: task_identifier is missing",
	)
	notAdmitted := basePreflightCase("repo not admitted")
	notAdmitted.allowlistRaw = "github.com/other/repo"
	notAdmitted.wantContains = []string{
		`preflight repo allowlist: repo "github.com/bborbe/foo" is not admitted`,
	}
	rows = append(rows, notAdmitted)
	return rows
}

// fileLineCases returns the check (c) failure rows.
func fileLineCases() []preflightCase {
	malformed := basePreflightCase("malformed file:line")
	malformed.fixture = fixtureWithField(verdict.FieldFileLine, "pkg/x.go")
	malformed.wantContains = []string{
		`preflight file:line: "pkg/x.go" is not a repo-relative <path>:<positive line>`,
	}

	refMissing := basePreflightCase("ref missing")
	refMissing.fixture = fixtureMutated(func(f *preflightFixture) { f.ref = "" })
	refMissing.wantContains = []string{"preflight file:line: ref is missing"}

	fileAbsent := basePreflightCase("file absent")
	fileAbsent.files = map[string][]byte{}
	fileAbsent.wantContains = []string{
		`preflight file:line: "pkg/x/y.go:3" does not resolve at ref abc123def:`,
		"not found: pkg/x/y.go",
	}
	fileAbsent.wantCalls = 1

	lineBeyond := basePreflightCase("line beyond file")
	lineBeyond.fixture = fixtureWithField(verdict.FieldFileLine, "pkg/x/y.go:999")
	lineBeyond.wantContains = []string{
		`preflight file:line: "pkg/x/y.go:999" does not resolve at ref abc123def: ` +
			"pkg/x/y.go has 3 lines",
	}
	lineBeyond.wantCalls = 1
	return []preflightCase{malformed, refMissing, fileAbsent, lineBeyond}
}

// preflightTableArgs builds the DescribeTable body function plus entries.
func preflightTableArgs(rows []preflightCase) []any {
	args := make([]any, 0, len(rows)+1)
	args = append(args, runPreflightCase)
	for _, row := range rows {
		args = append(args, Entry(row.name, row))
	}
	return args
}

// runPreflightCase runs one pre-flight row and asserts every expectation.
func runPreflightCase(row preflightCase) {
	ctx := context.Background()
	md, err := agentlib.ParseMarkdown(ctx, row.fixture.content())
	Expect(err).NotTo(HaveOccurred())
	reader := &fakeRepoReader{files: row.files}
	preflight, decision := specwriter.RunPreflight(
		ctx,
		md,
		reader,
		specwriter.ParseRepoAllowlist(row.allowlistRaw),
	)
	Expect(decision.Status).To(Equal(row.wantStatus))
	for _, want := range row.wantContains {
		Expect(decision.Message).To(ContainSubstring(want))
	}
	Expect(reader.calls).To(Equal(row.wantCalls))
	if row.wantStatus == agentlib.AgentStatusDone {
		Expect(preflight).NotTo(BeNil())
		return
	}
	Expect(preflight).To(BeNil())
}

var _ = Describe("RunPreflight success", func() {
	It("returns the validated preflight and calls the reader once", func() {
		ctx := context.Background()
		md, err := agentlib.ParseMarkdown(ctx, validPreflightFixture().content())
		Expect(err).NotTo(HaveOccurred())
		reader := &fakeRepoReader{files: defaultPreflightFiles()}
		preflight, decision := specwriter.RunPreflight(
			ctx,
			md,
			reader,
			specwriter.ParseRepoAllowlist(preflightAllowlist),
		)
		Expect(decision.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(preflight).NotTo(BeNil())
		Expect(preflight.DefectID).To(Equal(preflightDefectID))
		Expect(preflight.TaskIdentifier).To(Equal(preflightTaskID))
		Expect(preflight.Verdict).To(Equal(expectedPreflightVerdict()))
		section, ok := md.FindSection("## Observation")
		Expect(ok).To(BeTrue())
		Expect(preflight.Observation).To(Equal(section.Body))
		Expect(reader.calls).To(Equal(1))
		Expect(reader.lastRepo).To(Equal(preflightRepo))
		Expect(reader.lastRef).To(Equal(preflightRef))
		Expect(reader.lastPath).To(Equal(preflightFilePath))
	})

	It("normalizes a full github.com/owner/repo verdict repo to owner/repo", func() {
		ctx := context.Background()
		md, err := agentlib.ParseMarkdown(
			ctx,
			fixtureWithField(verdict.FieldRepo, "github.com/bborbe/foo").content(),
		)
		Expect(err).NotTo(HaveOccurred())
		reader := &fakeRepoReader{files: defaultPreflightFiles()}
		preflight, decision := specwriter.RunPreflight(
			ctx,
			md,
			reader,
			specwriter.ParseRepoAllowlist(preflightAllowlist),
		)
		Expect(decision.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(preflight).NotTo(BeNil())
		Expect(preflight.Verdict.Repo).To(Equal(preflightRepo))
		Expect(reader.calls).To(Equal(1))
		Expect(reader.lastRepo).To(Equal(preflightRepo))
	})
})

var _ = DescribeTable(
	"RunPreflight rejects unusable input before any reader call",
	preflightTableArgs(preReaderCases())...,
)

var _ = DescribeTable(
	"RunPreflight rejects a file:line that does not resolve at ref",
	preflightTableArgs(fileLineCases())...,
)

var _ = DescribeTable("RunPreflight refuses every repo with an empty allowlist",
	func(repo, normalized string) {
		ctx := context.Background()
		fixture := fixtureWithField(verdict.FieldRepo, repo)
		md, err := agentlib.ParseMarkdown(ctx, fixture.content())
		Expect(err).NotTo(HaveOccurred())
		reader := &fakeRepoReader{files: defaultPreflightFiles()}
		preflight, decision := specwriter.RunPreflight(
			ctx,
			md,
			reader,
			specwriter.ParseRepoAllowlist("  "),
		)
		Expect(decision.Status).To(Equal(agentlib.AgentStatusNeedsInput))
		Expect(decision.Message).To(
			ContainSubstring("preflight repo allowlist: repo " + strconv.Quote(normalized)),
		)
		Expect(preflight).To(BeNil())
		Expect(reader.calls).To(Equal(0))
	},
	Entry("owner/repo", "bborbe/foo", "github.com/bborbe/foo"),
	Entry("full github form", "github.com/bborbe/foo", "github.com/bborbe/foo"),
	Entry("another repo", "other/repo", "github.com/other/repo"),
)
