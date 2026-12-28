---
status: completed
spec: [003-defect-spec-handoff-and-emission]
summary: Added exported ParseVerdict/ParseFileLine wrappers in pkg/verdict and implemented pkg/specwriter with the approved bug-spec builder, repo allowlist, and three pre-flight checks covered by table-driven tests.
execution_id: eada1417-a05b-5a22-8765-c782b88c9ce9-exec-009-spec-003-spec-builder-and-preflight
dark-factory-version: dev
created: "2026-12-27T00:00:00Z"
queued: "2026-12-27T00:21:45Z"
started: "2026-12-27T00:36:44Z"
completed: "2026-12-27T00:44:30Z"
branch: dark-factory/defect-spec-handoff-and-emission
task: eada1417-a05b-5a22-8765-c782b88c9ce9
---

# Stage-2 spec builder and pre-flight checks

<summary>

- A High-confidence verdict can be turned into an approved bug spec ready for a pull request.
- The spec carries the approved marker, the approval time from an injected clock and a bug kind, and never a completed marker.
- The verdict text is placed only in the spec body, so a hostile verdict cannot forge the spec's frontmatter.
- The spec's summary, problem, reproduction and recommended fix are populated from the verdict and the operator's observation.
- The spec path and branch name are derived from the defect id and cannot escape their fixed prefixes.
- Three pre-flight checks decide whether a stage-2 task may proceed: the verdict and observation are usable, the target repository is on the allowlist, and the cited file and line exist at the recorded commit.
- Any failed pre-flight check returns a "needs input" outcome whose reason names the check that failed.
- An unset or empty repository allowlist admits nothing.
- The builder is testable without the network or a GitHub App, using an injected clock and a fake file reader.

</summary>

<objective>

Give the stage-2 role its deterministic front half: a builder that renders an approved `kind: bug` spec from a High-confidence verdict and the stage-2 task's observation, and three pre-flight checks that reject an unusable task before any GitHub write. The builder takes an injected clock so tests can pin the approval time, and it derives its path and branch from the defect id through the shared slug function so no untrusted text can escape the fixed prefixes.

</objective>

<context>

Read these before writing anything:

- `specs/in-progress/003-defect-spec-handoff-and-emission.md` — the spec this prompt implements. Read `## Desired Behavior` 5 and 6, `## Acceptance Criteria` AC6, AC10 and AC11, `## Failure Modes`, `## Security / Abuse Cases` and `## Constraints`.
- `docs/verdict-gate.md` — the verdict contract (`## Verdict` fields, `confidence`, `file:line` shape). **Do not edit it.**
- `pkg/verdict/verdict.go` — read `Verdict`, `VerdictFieldOrder`, `Field*` constants, `ConfidenceHigh/Medium/Low`, `VerdictSectionHeading`, `extractFields`, `newVerdict`, `parseOutcome` and `lastYAMLBlock`.
- `pkg/verdict/lineguard.go` — read `parseFileLine`, `validRepoRelativePath` and `lineCount`. The stage-2 `file:line` check must use the same path rules and the same line-count formula (a single trailing newline is not an extra line).
- `pkg/verdict/gate.go` — read the pinned rule messages (`verdict section missing`, `verdict yaml block missing`, `verdict yaml does not parse`, `field %q is missing or empty`, `confidence ... below High`) so stage-2's messages read consistently.
- `pkg/verdict/step_test.go`, `pkg/verdict/verdict_test.go` — the existing verdict test fixtures and style.
- `pkg/slug/slug.go` — **prompt 1's deliverable**. `slug.Slug(defectID)` is the shared slug rule (lower-case, runs of non-`[a-z0-9]` collapsed to `-`). If it is missing, follow requirement 0.
- `pkg/handoff/task.go` — **prompt 1's deliverable**. Read it to see the exact stage-2 task shape you receive (frontmatter `defect_id`, `ref`, `task_identifier`, body `## Observation` and `## Verdict`).
- `pkg/verdict/verdict_suite_test.go` and `pkg/factory/factory_suite_test.go` — the Ginkgo suite shape to copy for a new `pkg/specwriter` suite.
- `docs/dod.md` — the Definition of Done for this repo.
- `/home/node/.claude/CLAUDE.md` — the container's execution rules.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md` — Ginkgo/Gomega suite and `DescribeTable` conventions.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md` — `github.com/bborbe/errors`; never `fmt.Errorf`, never `context.Background()` inside `pkg/`.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-time-injection.md` — inject `libtime.CurrentDateTimeGetter`; never read the wall clock inside the builder.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-precommit.md` — linter limits that apply to test files too (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, golines max-len 100).
- `prompts/completed/004-spec-002-verdict-gate.md` — house style for pinned message tables and table-driven specs.

**Verified facts about the current code and libraries:**

- `pkg/verdict` exports `Verdict` (`DefectID`, `Service`, `Repo`, `FileLine`, `RootCause`, `RecommendedFix`, `Evidence`, `Confidence` string fields), `VerdictFieldOrder`, the `Field*` constants, `ConfidenceHigh/Medium/Low`, `VerdictSectionHeading = "## Verdict"`, `Decision{Status agentlib.AgentStatus; Message string}` and `PrefixMessage`. `extractFields(ctx, md) (fields, parseOutcome)` and `newVerdict(fields) Verdict` are unexported; `parseFileLine(fileLine string) (string, int, bool)` is unexported in `pkg/verdict/lineguard.go`.
- `agentlib.Markdown` is `{Frontmatter TaskFrontmatter; Preamble string; Sections []Section}`; `FindSection(heading string) (*Section, bool)`; `Section{Heading, Body string}` with no trailing newline in `Body`. `agentlib.ParseMarkdown(ctx, content)` splits at column-0 `# ` / `## ` headings.
- `agentlib.AgentStatus` values: `Done`, `InProgress`, `Failed`, `NeedsInput`.
- `github.com/bborbe/time`: `libtime.CurrentDateTimeGetter` is `interface { Now() libtime.DateTime }`; `libtime.DateTime` has `Time() time.Time` and `String()` (RFC3339Nano). `libtime.CurrentDateTimeGetterFunc` adapts a `func() DateTime`; `libtime.NewCurrentDateTime()` returns a settable getter. The spec frontmatter files in this repo render `approved: "2026-12-26T22:53:55Z"` (RFC3339 UTC, quoted).
- `github.com/bborbe/errors`: `errors.Errorf(ctx, format, args...)`, `errors.Wrapf(ctx, err, format, args...)`, `errors.New(ctx, message)`. Import as `"github.com/bborbe/errors"`.
- `gopkg.in/yaml.v3` is a direct dependency; `delivery.ParseMarkdownFrontmatter(content) (map[string]any, string)` from `github.com/bborbe/agent/delivery` is available for tests.

**Pinned pre-flight failure messages** (the `## Failure` must name the failed check; use these exact prefixes so the table can assert them):

| Failed check | Message (raw, before `> ` prefixing) |
|---|---|
| verdict missing / no yaml block / unparseable | `preflight verdict: verdict section missing` / `preflight verdict: verdict yaml block missing` / `preflight verdict: verdict yaml does not parse` |
| confidence Medium or Low | `preflight verdict: confidence <value> is below High` (value unquoted) |
| confidence other than High | `preflight verdict: confidence %q is not High` (value `%q`-quoted) |
| required verdict field empty | `preflight verdict: field %q is missing or empty` (`root_cause`, `recommended_fix` or `repo`) |
| observation missing / empty | `preflight observation: ## Observation section missing` / `preflight observation: ## Observation section is empty` |
| task frontmatter `defect_id` missing | `preflight task: defect_id is missing` |
| task frontmatter `task_identifier` missing | `preflight task: task_identifier is missing` |
| repo not on allowlist | `preflight repo allowlist: repo "github.com/<owner>/<repo>" is not admitted` |
| `file:line` malformed | `preflight file:line: %q is not a repo-relative <path>:<positive line>` |
| `ref` missing | `preflight file:line: ref is missing` |
| file absent at ref | `preflight file:line: %q does not resolve at ref %s: <reader error>` |
| line beyond file | `preflight file:line: %q does not resolve at ref %s: %s has %d lines` (file:line, ref, path, line count) |

<!-- Open questions for the reviewer — decisions taken here, each with the alternative:

     1. `pkg/verdict` gains two thin exported wrappers (`ParseVerdict`, `ParseFileLine`)
        instead of `pkg/specwriter` re-implementing the yaml-block extraction and the
        `<path>:<line>` parser. The wrappers call the existing unexported helpers, so the
        gate rules and `docs/verdict-gate.md` are unchanged. Alternative: duplicate the
        parsing in `pkg/specwriter` (risking drift). The wrappers are additive and tested
        in `pkg/verdict/parse_test.go`.

     2. The `## Summary` body is pinned to `Bug in <repo> at <file:line> (defect <defect_id>).`
        The spec names the section but not its content; AC10 asserts the three content
        sections, and this prompt also asserts Summary is non-empty. Alternative: reuse
        `root_cause` in Summary (duplicates `## Problem`).

     3. Stage-2 frontmatter is `status: approved`, `approved: "<RFC3339 UTC>"`, `kind: bug`
        and nothing else (no `completed` key). The spec does not mention a `title` or
        `branch` frontmatter key for the spec; none is added. The verdict text is never
        interpolated into frontmatter.

     4. `RunPreflight` also requires the stage-2 task's `defect_id` and `task_identifier`
        frontmatter and a non-empty `ref` (defensive checks beyond AC6's table). The
        stage-2 handoff always writes them; failing loudly keeps a malformed task from
        producing a PR whose `Task:` line is empty. Alternative: fall back to empty values.

     5. `RepoAllowlist.Admits` accepts `owner/repo` and normalizes it to
        `github.com/owner/repo` before exact comparison; an entry is never treated as a
        glob or a negation. This matches the spec's "exact `github.com/owner/repo` entries
        (no globs, no negations)". -->

</context>

<requirements>

0. **Fail-loud sentinel.** Confirm `pkg/slug/slug.go` exists and exports `Slug`, and `pkg/handoff/task.go` exists. If `pkg/slug` is missing, stop and report `"status":"failed"` with the message `stage-1 handoff not yet deployed (prompt 1 of spec 003)`. Never report `needs_input` for a missing prerequisite.

1. **Export the two parsers from `pkg/verdict`** (`pkg/verdict/parse.go`, with the repo's BSD license header):

   ```go
   // ParseVerdict parses the ## Verdict section of md into a Verdict. It
   // returns an error naming the parse failure when the section is missing,
   // has no fenced yaml block, or the yaml does not parse.
   func ParseVerdict(ctx context.Context, md *agentlib.Markdown) (Verdict, error)

   // ParseFileLine parses "<repo-relative path>:<positive integer>" using the
   // same rule as the verdict gate (rule e) and the line guard.
   func ParseFileLine(fileLine string) (string, int, bool)
   ```

   - `ParseVerdict` calls the existing `extractFields(ctx, md)` and switches on `parseOutcome`: `parseNoSection` → `errors.Errorf(ctx, "verdict section missing")`; `parseNoBlock` → `errors.Errorf(ctx, "verdict yaml block missing")`; `parseInvalidYAML` → `errors.Errorf(ctx, "verdict yaml does not parse")`; `parseOK` → `newVerdict(parsed), nil`.
   - `ParseFileLine` returns `parseFileLine(fileLine)`.
   - **Do not change any gate rule, message, or existing test.** These are additive wrappers.
   - Add `pkg/verdict/parse_test.go` (`package verdict_test`, reusing `pkg/verdict/verdict_test.go`'s helpers) covering: `ParseVerdict` on a valid task returns the eight fields; missing section, no yaml block and invalid yaml each return an error with the pinned text; `ParseFileLine` accepts `pkg/x/y.go:3` and rejects `pkg/x.go`, `pkg/x.go:0`, `pkg/x.go:-1`, `pkg/x.go:abc`, `/abs/x.go:3`, `a/../x.go:3`.

2. **New package `pkg/specwriter`** with `pkg/specwriter/specwriter_suite_test.go` (`package specwriter_test`, same suite shape as `pkg/verdict/verdict_suite_test.go`: `time.Local = time.UTC`, `format.TruncatedDiff = false`, `RegisterFailHandler(Fail)`, 60 s timeout, `RunSpecs(t, "Specwriter Suite", ...)`).

3. **Repo allowlist** (`pkg/specwriter/allowlist.go`):

   ```go
   // RepoAllowlist is the comma-separated list of exact github.com/owner/repo
   // entries admitted for emission.
   type RepoAllowlist []string

   // ParseRepoAllowlist parses the REPO_ALLOWLIST value: comma-separated exact
   // "github.com/owner/repo" entries. Whitespace around entries is trimmed and
   // empty entries are dropped. An unset or empty value yields an empty
   // allowlist that admits nothing.
   func ParseRepoAllowlist(raw string) RepoAllowlist

   // Admits reports whether repo ("owner/repo", or already "github.com/owner/repo")
   // is admitted by exact match. No globs, no negations; matching is case-sensitive.
   func (a RepoAllowlist) Admits(repo string) bool
   ```

   - `ParseRepoAllowlist`: `strings.Split(raw, ",")`, `strings.TrimSpace` each, drop empties.
   - `Admits`: normalize `repo` by prefixing `github.com/` when it does not already start with `github.com/`; return true iff any entry equals the normalized value exactly. No wildcard or `!` handling — a `*` or `!` entry is a literal that never matches a real repo.
   - Test `pkg/specwriter/allowlist_test.go` with a `DescribeTable`: empty and whitespace-only admit nothing; a single exact entry admits its `owner/repo` and its `github.com/owner/repo` form; comma-separated with spaces admits each; `github.com/bborbe/*` admits nothing; `!github.com/bborbe/foo` admits nothing; case differences do not match; `github.com/bborbe/foo/extra` does not admit `bborbe/foo`; an unrelated repo is not admitted.

4. **Spec builder** (`pkg/specwriter/spec.go`):

   ```go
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
   func SpecPath(defectID string) string

   // BranchName returns "defect-spec/<slug>" for defectID.
   func BranchName(defectID string) string

   // BuildSpec builds the approved kind: bug spec from input and the injected
   // clock. The clock supplies the approved instant; it is never read from the
   // wall clock inside the builder.
   func BuildSpec(
       ctx context.Context,
       input BuildInput,
       clock libtime.CurrentDateTimeGetter,
   ) (*Spec, error)
   ```

   - `SpecPath` = `"specs/in-progress/bug-" + slug.Slug(defectID) + ".md"`; `BranchName` = `"defect-spec/" + slug.Slug(defectID)`.
   - `BuildSpec` validates (returning `errors.Errorf` naming the field): non-empty `DefectID` and non-empty `slug.Slug(DefectID)`; non-empty `Verdict.Repo`, `Verdict.RootCause`, `Verdict.RecommendedFix`; non-empty `Observation`; non-nil `clock`. Defense in depth: reject a computed `Path` that does not start with `specs/in-progress/` or contains `..`, and a `Branch` that contains `..`.
   - `Spec.Repo = input.Verdict.Repo`, `Spec.Path = SpecPath(input.DefectID)`, `Spec.Branch = BranchName(input.DefectID)`, `Spec.DefectID = input.DefectID`, `Spec.TaskIdentifier = input.TaskIdentifier`, `Spec.Title = "Defect spec " + slug.Slug(input.DefectID)`.
   - `approvedAt := clock.Now().Time().UTC().Format(time.RFC3339)`.
   - Render `Spec.Content` exactly in this shape (no `completed` key anywhere; the verdict values go only into the body sections):

     ```
     ---
     status: approved
     approved: "<approvedAt>"
     kind: bug
     ---

     ## Summary

     Bug in <Repo> at <FileLine> (defect <DefectID>).

     ## Problem

     <RootCause>

     ## Reproduction

     <Observation>

     ## Recommended Fix

     <RecommendedFix>
     ```

     `approved` is `strconv.Quote(approvedAt)`. `RootCause`, `Observation` and `RecommendedFix` are written verbatim (no trimming, escaping or re-indentation). The frontmatter is built only from the fixed keys above plus the injected clock — never from any verdict text.
   - Test `pkg/specwriter/spec_test.go` with a `DescribeTable` over **at least two distinct verdict inputs** (AC10). For each: parse the spec frontmatter with `delivery.ParseMarkdownFrontmatter` and assert `status == "approved"`, `approved == fixedTime.UTC().Format(time.RFC3339)` (injected clock), `kind == "bug"`, and that the `completed` key is absent; parse the spec body with `agentlib.ParseMarkdown` and assert `## Summary`, `## Problem`, `## Reproduction` and `## Recommended Fix` exist and that Problem/Reproduction/Recommended Fix contain the input's `RootCause` / `Observation` / `RecommendedFix` verbatim. Assert `Spec.Repo == verdict.Repo`, `Spec.Path == "specs/in-progress/bug-<slug>.md"`, `Spec.Branch == "defect-spec/<slug>"`.
   - **Forged frontmatter (AC11):** a row whose verdict body carries `status: completed` and `approved: 1999-01-01T00:00:00Z` (in `RootCause` and/or `RecommendedFix`) still yields a spec whose frontmatter is `status: approved`, `approved` from the injected clock, and has no `completed` key; the forged text appears only in the body sections.
   - **Slug/path safety:** a `DefectID` of `../evil` yields `Spec.Path == "specs/in-progress/bug--evil.md"` and `Spec.Branch == "defect-spec/-evil"` (no `..`, still under the fixed prefixes); `a/b` yields `a-b`.
   - **Error paths:** empty `DefectID`, empty `Repo`/`RootCause`/`RecommendedFix`, empty `Observation` and nil `clock` each return an error naming the field.

5. **Pre-flight checks** (`pkg/specwriter/preflight.go`):

   ```go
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
   // check (raw, not yet "> "-prefixed) using the pinned prefixes in the
   // prompt context.
   func RunPreflight(
       ctx context.Context,
       md *agentlib.Markdown,
       reader RepoReader,
       allowlist RepoAllowlist,
   ) (*Preflight, verdict.Decision)
   ```

   Implement the checks in this order; return the first failure as `verdict.Decision{Status: agentlib.AgentStatusNeedsInput, Message: ...}`:

   **(a) Verdict and observation.**
   1. `v, err := verdict.ParseVerdict(ctx, md)`; on error → `preflight verdict: <err.Error()>`.
   2. `v.Confidence` must equal `verdict.ConfidenceHigh`; `Medium`/`Low` → `preflight verdict: confidence <v> is below High`; any other value → `preflight verdict: confidence %q is not High`.
   3. Required fields `root_cause`, `recommended_fix`, `repo`: each must be non-empty after `strings.TrimSpace`; empty → `preflight verdict: field %q is missing or empty` with the contract field name (`root_cause`, `recommended_fix`, `repo`).
   4. `## Observation`: `md.FindSection("## Observation")`; missing → `preflight observation: ## Observation section missing`; `strings.TrimSpace(section.Body) == ""` → `preflight observation: ## Observation section is empty`.
   5. Frontmatter `defect_id` via `md.Frontmatter.String("defect_id")`; missing/empty → `preflight task: defect_id is missing`.
   6. Frontmatter `task_identifier` via `md.Frontmatter.String("task_identifier")`; missing/empty → `preflight task: task_identifier is missing`.

   **(b) Repo allowlist.** `allowlist.Admits(v.Repo)` must be true; false → `preflight repo allowlist: repo "github.com/<v.Repo>" is not admitted` (normalize to `github.com/` prefix only when `v.Repo` does not already start with it).

   **(c) `file:line` at `ref`.**
   1. `path, line, ok := verdict.ParseFileLine(v.FileLine)`; `!ok` → `preflight file:line: %q is not a repo-relative <path>:<positive line>` (the `file:line` value `%q`-quoted).
   2. `ref, ok := md.Frontmatter.String("ref")`; `!ok || strings.TrimSpace(ref) == ""` → `preflight file:line: ref is missing`.
   3. `content, err := reader.FileAtRef(ctx, v.Repo, ref, path)`; on error → `preflight file:line: %q does not resolve at ref %s: %s` (fileLine, ref, err.Error()).
   4. Count lines with the line guard's formula: `len(strings.Split(strings.TrimSuffix(string(content), "\n"), "\n"))`. If the count is less than `line` → `preflight file:line: %q does not resolve at ref %s: %s has %d lines` (fileLine, ref, path, count).

   On success return `&Preflight{DefectID: defectID, TaskIdentifier: taskID, Verdict: v, Observation: observationSection.Body}` and `verdict.Decision{Status: agentlib.AgentStatusDone}`.

   Test `pkg/specwriter/preflight_test.go` with a hand-written fake `RepoReader` (content map keyed by `repo/ref/path`, call counter, optional error) and a stage-2 task fixture builder (frontmatter `defect_id`, `ref`, `task_identifier`; body `## Observation`, `## Verdict` with a fenced yaml block):
   - success row: all fields returned, status `Done`, reader called once with `(repo, ref, path)`;
   - AC6 table, one row per failure case: missing `## Verdict`; unparseable yaml; no yaml block; `root_cause` empty; `recommended_fix` empty; `repo` empty; `confidence: Medium`; `confidence: Low`; `## Observation` missing; `## Observation` empty; `file:line` malformed; `ref` missing; file absent (fake returns an error); line beyond the file's line count (fake returns a 3-line file, cite `:999`); repo not admitted by the allowlist; `defect_id` missing; `task_identifier` missing. Each row asserts `decision.Status == agentlib.AgentStatusNeedsInput` and the message contains the pinned prefix and the expected detail (check name, field, path, ref, line count, repo). Assert the reader is called **zero** times for every row that fails before check (c), and once for the check-(c) rows.
   - The success row uses a reader returning `"line one\nline two\nline three\n"` and `file:line: pkg/x/y.go:3`.
   - A `describe`/row for the repo allowlist with an empty allowlist refuses every repo.

6. **Self-check before finishing.** Re-run `<verification>` and confirm every line passes. Walk AC6, AC10 and the AC11 forged-frontmatter and slug rows against your tests and confirm each is actually asserted (status, message text, frontmatter values, section bodies, reader call counts). Confirm `docs/verdict-gate.md` is unchanged and `pkg/verdict`'s existing tests still pass.

</requirements>

<constraints>

- **Reuse, don't import.** Implement the spec builder and the GitHub interfaces in this repo with its own types. Do not import `agent-sentry-issue-analyzer` or add a dependency on it.
- **Stage-1 gate rules in `docs/verdict-gate.md` are unchanged.** Do not edit that page and do not change `pkg/verdict` gate behaviour. The two new exported wrappers in `pkg/verdict/parse.go` must call the existing unexported helpers and change no message or rule.
- **No new Claude prompt.** `pkg/prompts` is untouched. The stage-2 role is deterministic Go code.
- **`REPO_ALLOWLIST`** is a comma-separated list of exact `github.com/owner/repo` entries (no globs, no negations); an unset or empty allowlist refuses every repo. Do not add wildcard or negation support.
- **Injected clock.** The `approved` timestamp comes from the injected `libtime.CurrentDateTimeGetter`; never read the wall clock inside the builder.
- **Untrusted verdict text:** the verdict values are written only into the spec body sections, never into frontmatter. `defect_id` is slugged before it becomes a path or branch component; the computed spec path stays under `specs/in-progress/` and the branch under `defect-spec/` (no `..`, no leading `/`).
- **Watcher predicate:** do not add a `prompts/in-progress` check and do not write the literal `prompts/in-progress` into `pkg/` or `docs/`.
- **Scope.** This prompt creates `pkg/verdict/parse.go` (+ test) and `pkg/specwriter` (`allowlist.go`, `spec.go`, `preflight.go` + suite/tests). It does **not** add the GitHub writer, the GitHub App client, the stage-2 agent step, the dispatch wiring, `REPO_ALLOWLIST` env plumbing, docs, scenario or changelog — those belong to later prompts of this spec. Do not edit `pkg/factory`, `pkg/handoff`, `pkg/slug`, `main.go`, `cmd/run-task/main.go`, `k8s/`, `README.md`, `CHANGELOG.md`, `scenarios/` or `docs/verdict-gate.md`.
- Do NOT change the `github.com/bborbe/agent` module or its version. No `go get` of a new module, no version bump, never `-mod=vendor`.
- Do NOT commit — dark-factory handles git.
- Existing tests must still pass.

</constraints>

<verification>

Run every line from the repo root. All must pass.

```bash
make test          # new pkg/specwriter and pkg/verdict parse tests run here
make precommit     # must exit 0

# new files exist
test -f pkg/verdict/parse.go
test -f pkg/specwriter/allowlist.go
test -f pkg/specwriter/spec.go
test -f pkg/specwriter/preflight.go
test -f pkg/specwriter/specwriter_suite_test.go

# pinned spec contract strings
grep -qF 'status: approved' pkg/specwriter/spec.go
grep -qF 'kind: bug' pkg/specwriter/spec.go
grep -qF 'approved:' pkg/specwriter/spec.go
grep -qF 'specs/in-progress/bug-' pkg/specwriter/spec.go
grep -qF 'defect-spec/' pkg/specwriter/spec.go

# pinned pre-flight prefixes
grep -qF 'preflight verdict:' pkg/specwriter/preflight.go
grep -qF 'preflight observation:' pkg/specwriter/preflight.go
grep -qF 'preflight repo allowlist:' pkg/specwriter/preflight.go
grep -qF 'preflight file:line:' pkg/specwriter/preflight.go

# new code reaches at least 80% statement coverage
go test -mod=mod -coverprofile=/tmp/specwriter-cover.out ./pkg/specwriter/...
test "$(go tool cover -func=/tmp/specwriter-cover.out | tail -1 | sed -E 's/.* ([0-9]+)\.[0-9]+%/\1/')" -ge 80

# project conventions
! grep -rn 'fmt\.Errorf' pkg/specwriter/ pkg/verdict/parse.go
! grep -rn 'context\.Background()' --include='*.go' --exclude='*_test.go' pkg/specwriter/
! grep -rq 'prompts/in-progress' pkg/ docs/

# the gate rules page is untouched (diff against the existing tracked content is checked by precommit/lint; confirm no local edit)
grep -qF 'Verdict gate — rules a–k' docs/verdict-gate.md
```

</verification>
