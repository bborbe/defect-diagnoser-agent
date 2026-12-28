---
status: completed
spec: [003-defect-spec-handoff-and-emission]
summary: 'Implemented the stage-1 to stage-2 defect-spec handoff: pkg/slug, pkg/handoff (vault writer, deterministic UUID5 task renderer, idempotent handoff step), factory wiring, factory specs, and CHANGELOG entry.'
execution_id: eada1417-a05b-5a22-8765-c782b88c9ce9-exec-008-spec-003-stage1-handoff
dark-factory-version: dev
created: "2026-12-27T00:00:00Z"
queued: "2026-12-27T00:15:53Z"
started: "2026-12-27T00:15:54Z"
completed: "2026-12-27T00:36:43Z"
branch: dark-factory/defect-spec-handoff-and-emission
task: eada1417-a05b-5a22-8765-c782b88c9ce9
---

# Stage-1 handoff: create the stage-2 `defect-spec` task after a High verdict completes

<summary>

- A `defect-diagnose` task that finishes with a High-confidence verdict now creates the next-stage task on its own.
- The new task is written to the same vault as the diagnosis task, under a deterministic name derived from the defect id.
- The new task carries the same defect id, stage, target vault and the diagnosed commit, so the next stage knows where to look.
- The diagnosis text and the verdict text are copied into the new task unchanged, byte for byte.
- The new task's identifier is derived deterministically from the defect id, so retries and replays produce the same task rather than duplicates.
- A second handoff for an already-created next-stage task writes nothing.
- A task that escalates (below High, failed gate, or an existing failure) never creates a next-stage task.
- If writing the next-stage task fails, the diagnosis task is not marked complete; it records the failure and stays retryable.
- When the write succeeds on a retry, the diagnosis task completes and the next-stage task exists.
- The vault endpoint and its caller header are read from the existing environment channel, and a missing endpoint fails loudly.

</summary>

<objective>

Close the gap between stage 1 (the diagnoser) and stage 2 (the spec writer): when the `ai_review` step passes the verdict gate and the line guard and the task is about to complete, create the stage-2 `defect-spec` task through the vault write endpoint the binary already reaches, so no person has to copy the verdict into a new task by hand. The handoff is idempotent by a deterministic identifier, never fires on an escalation, and a write failure keeps the stage-1 task incomplete with a `## Failure` naming the write error.

</objective>

<context>

Read these before writing anything:

- `specs/in-progress/003-defect-spec-handoff-and-emission.md` — the spec this prompt implements. Read `## Desired Behavior` 1, 2 and 3, `## Acceptance Criteria` AC2, AC3 and AC10, `## Failure Modes`, `## Security / Abuse Cases` and `## Constraints`.
- `docs/verdict-gate.md` — the stage-1 rule set. **Do not edit it.** The gate, the line guard and the `## Verdict` contract are unchanged.
- `pkg/verdict/step.go` — read `NewAIReviewStep`, `stepWrapper.Run`, `afterHeading` and `PrefixMessage`. The existing ai_review wrapper records `phase`, runs `gate.Review`, removes `## Failure` and returns `Result{Status: Done, NextPhase: "done"}` on success. `verdict.PrefixMessage` is exported and is the only prefixing helper you should use.
- `pkg/verdict/gate.go` — read `Gate.Review` and `Decision` to understand what "ai_review passed" means.
- `pkg/factory/factory.go` — the file you change. Read `CreateClaudeRunner`, `CreateAgent`, `CreateAgentFromRunner`, `CreateAgentProvider`, `TaskTypeDefectDiagnose` and `serviceName`.
- `pkg/factory/factory_test.go`, `pkg/factory/factory_suite_test.go`, `pkg/factory/diagnoser_dispatch_test.go`, `pkg/factory/phase_chain_test.go` — the existing Ginkgo/Gomega specs. `phase_chain_test.go`'s `runChain` helper drives the real seam and the real file deliverer; it will need a vault-writer fake.
- `main.go` and `cmd/run-task/main.go` — read only. `main.go` calls `factory.CreateAgentProvider(...)`; `cmd/run-task/main.go` calls `factory.CreateAgent(...)`. **Neither signature changes in this prompt**, so both must keep compiling unchanged.
- `agent/scripts/vault-read.sh` and `docs/observation-scripts.md` — the existing git-rest path/encoding contract (`GET ${GIT_REST_URL}/api/v1/files/<encoded path>`, spaces percent-encoded, `%` encoded first).
- `docs/dod.md` — the Definition of Done for this repo.
- `/home/node/.claude/CLAUDE.md` — the container's execution rules.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md` — Ginkgo/Gomega suite and `DescribeTable` conventions.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md` — `github.com/bborbe/errors`; never `fmt.Errorf`, never `context.Background()` inside `pkg/`.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-precommit.md` — linter limits that apply to test files too (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, golines max-len 100, `dupl`).
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-factory-pattern.md` — `Create*` prefix, zero business logic in a factory.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-mocking-guide.md` — hand-written fakes vs counterfeiter (this repo has no `//counterfeiter:generate` directives for its own interfaces; write small fakes in `_test.go`).
- `prompts/completed/004-spec-002-verdict-gate.md` and `prompts/completed/006-spec-002-wiring-dispatch-and-docs.md` — house style for this repo: verified framework facts, pinned strings, seam tests, and open-question comments.

**Framework facts, all verified while writing this prompt against `github.com/bborbe/agent v0.159.1`:**

- `agentlib.Markdown` is `{Frontmatter TaskFrontmatter; Preamble string; Sections []Section}`. `Section` is `{Heading string; Body string}`; `Body` has no trailing newline. `FindSection(heading string) (*Section, bool)` returns a pointer; `ReplaceSection(section Section)` replaces or appends; `Sections` is an exported slice. `Marshal(ctx) (string, error)` renders frontmatter with `yaml.Marshal` and each section as `<heading>\n\n<body>\n`.
- `agentlib.TaskFrontmatter` is `map[string]interface{}` with `String(key string) (string, bool)`. `String` returns `ok=false` when the key is absent or holds a non-string.
- `agentlib.ParseMarkdown(ctx, content) (*Markdown, error)` splits sections at every column-0 `# ` or `## ` line; `### ` and deeper stay in the parent section.
- `agentlib.Step` is `{Name() string; ShouldRun(ctx, *Markdown) (bool, error); Run(ctx, *Markdown) (*Result, error)}`. `Result` carries `Status AgentStatus`, `NextPhase string`, `Message string`. `AgentStatus` values are `Done`, `InProgress`, `Failed`, `NeedsInput`.
- `agentlib.StepRunner.Run` calls `ShouldRun`, then `Run`, then `md.Marshal`, then `deliverer.DeliverResult(AgentResultInfo{Status, Output, Message, NextPhase, ...})`. A step that returns a non-nil error stops the runner before delivery.
- `delivery.NewPassthroughContentGenerator()` applies `status`/`phase` frontmatter from the result and, for `Failed`/`NeedsInput`, splices a `## Failure` section from `result.Message`. For `NeedsInput` it sets `assignee: ""` and `previous_assignee: <old>` and preserves `phase`; for `Failed` it keeps the assignee and preserves `phase`. `delivery.ParseMarkdownFrontmatter(content)` returns `(map[string]any, body)`.
- `claude.AgentStep.ShouldRun` returns `false` only when its output section exists and is a genuine success with **no** `## Failure` section present. So a retry after a failure re-runs the model step.
- `github.com/bborbe/errors`: `errors.Errorf(ctx, format, args...)`, `errors.Wrapf(ctx, err, format, args...)`, `errors.New(ctx, message)`, `errors.Is`, `errors.As`. Import as `"github.com/bborbe/errors"`.
- `github.com/google/uuid` is already in `go.mod` as an indirect dependency (v1.6.0). `uuid.NewSHA1(space UUID, data []byte) UUID` returns a version-5 UUID; `uuid.MustParse(s)` and `uuid.Parse(s)` exist. Importing it directly makes `go mod tidy` promote it to a direct require — that is expected and allowed. **Do not change the `github.com/bborbe/agent` module version.**

**Verified facts about the current code, read while writing this prompt:**

- `pkg/factory/factory.go` has exactly two call sites of `CreateAgentFromRunner`: inside `CreateAgent` and inside `CreateAgentProvider`. `cmd/run-task/main.go` calls `factory.CreateAgent(...)`; `main.go` calls `factory.CreateAgentProvider(...)`. Grep for both before you start and confirm the list has not grown.
- `CreateAgentFromRunner` currently takes `(runner claudelib.ClaudeRunner, agentDir claudelib.AgentDir, envContext map[string]string)` and returns `*agentlib.Agent`. `CreateAgent` takes `(claudeConfigDir, agentDir, allowedTools, model, claudeEnv, envContext)`; `CreateAgentProvider` takes the same six.
- `CreateAgentProvider`'s map currently has three entries (`defect-diagnose`, `healthcheck`, `oauth-probe`) and shares one `runner` with the liveness agent.
- The existing `phase_chain_test.go` has ten cases (a)–(j) and a `runChain(entryPhase, taskContent, responses...)` helper that calls `CreateAgentFromRunner` and `factory.CreateFileResultDeliverer`.
- `k8s/defect-diagnoser-agent-config.yaml` carries `CLAUDE_ENV: "GIT_REST_URL=http://vault-obsidian-personal:9090,PROMETHEUS_URL=http://prometheus.monitoring:9090"`. The `claudeEnv` map passed to the factory is parsed from `CLAUDE_ENV` (and the Anthropic overrides) by both entry points.

<!-- Open questions for the reviewer — decisions taken here, each with the alternative:

     1. Stage-2 task `title`: the spec's AC2 says only "a quoted `title`". This prompt
        copies the stage-1 task's `title` frontmatter when non-empty, else falls back to
        `Defect Spec <defect_id-slug>`. Alternative: a fixed prefix such as
        `Defect Spec: <stage-1 title>`. The quoted rendering (the unquoted-`:` trap) is
        pinned either way; only the value choice is open.

     2. Stage-1 `## Plan` `head_sha`: parsed from a `head_sha: <sha>` line inside the
        `## Plan` section body (the shape the existing phase-chain fixture uses). If the
        line is absent or empty, the handoff fails (the stage-1 task is not completed) so
        the operator can fix the plan or retry. Alternative: default `ref` to empty and
        let stage 2 fail its file:line check. Failing at handoff keeps a broken `ref` out
        of the stage-2 task.

     3. Idempotency mechanism: AC3 says "a second run of the handoff for an already-created
        stage-2 task writes nothing (the fake writer's call count stays 1 across both
        runs)". This prompt implements that with a `VaultWriter.Exists` probe (GET
        `/api/v1/files/<path>`; 404 = false) before `Write`, so the second run never calls
        `Write`. Alternative: let the write itself be idempotent and count it — that would
        make the fake's `Write` call count 2, contradicting AC3. The GET path reuses the
        exact encoding contract of `agent/scripts/vault-read.sh`.

     4. Gateway header: the spec says "with the gateway initiator header". The fleet's
        frozen header name is `X-Gateway-Initator` (deliberate misspelling, no second `i`,
        per the git-rest contract) and this prompt sets it to `defect-diagnoser-agent`.
        No `X-Gateway-Secret` is sent because the spec's Assumptions say the write endpoint
        accepts a POST with the initiator header and `GATEWAY_SECRET` is not in this
        binary's env. If the deployed git-rest also requires the shared secret, a follow-up
        must add it (and must not log it).

     5. Handoff hook placement: `handoff.NewStep` wraps the already-wrapped verdict
        ai_review step from the outside. This keeps `pkg/verdict` untouched (the spec
        freezes the gate rules) and runs the handoff only after `gate.Review` and the
        line guard passed and the stale `## Failure` was removed. On a handoff failure the
        outer step returns `failed` with a `verdict.PrefixMessage`-prefixed message, so the
        framework keeps the assignee and writes `## Failure`. Alternative: an interface
        injected into `verdict.NewAIReviewStep`; that would touch `pkg/verdict` and its
        tests for no behavioural gain. -->

</context>

<requirements>

0. **Fail-loud sentinel.** Before writing anything, confirm `pkg/verdict/step.go`, `pkg/verdict/gate.go` and `pkg/verdict/lineguard.go` exist and that `pkg/verdict` exports `NewGate`, `Decision`, `NewAIReviewStep` and `PrefixMessage` (grep for `func PrefixMessage`). If `pkg/verdict` is missing, stop and report `"status":"failed"` with the message `verdict gate not yet deployed (spec 002)`. Never report `needs_input` for a missing prerequisite.

1. **New package `pkg/slug`** — one tiny deterministic slug function shared by stage 1 (task path) and stage 2 (spec path, branch). Create `pkg/slug/slug.go` (with the repo's BSD license header, copied from `pkg/verdict/verdict.go`):

   ```go
   // Package slug turns an untrusted defect_id into a path-safe slug.
   package slug

   // Slug returns defectID lower-cased with every maximal run of characters
   // outside [a-z0-9] collapsed to a single '-'. Leading and trailing hyphens
   // are NOT trimmed, so a non-empty defectID always yields a non-empty slug.
   // The result contains only [a-z0-9-], so it can never carry '/' or '..' into
   // a vault path or a git branch name.
   func Slug(defectID string) string
   ```

   Rule: `strings.ToLower`, then replace each maximal run matching `[^a-z0-9]+` with `-`. Do not trim. `Slug("")` returns `""`. Write `pkg/slug/slug_suite_test.go` (same shape as `pkg/verdict/verdict_suite_test.go`: `package slug_test`, `time.Local = time.UTC`, `format.TruncatedDiff = false`, `RegisterFailHandler(Fail)`, 60 s timeout, `RunSpecs(t, "Slug Suite", ...)`) and `pkg/slug/slug_test.go` with a `DescribeTable` covering at minimum: `defect-1` → `defect-1`; `Defect_1` → `defect-1`; `ABC` → `abc`; `a---b` → `a-b`; `../a/b` → `-a-b`; `a/b` → `a-b`; `!!!` → `-`; `""` → `""`. Also assert no output contains `/` or `..`.

2. **New package `pkg/handoff`** — the stage-1 handoff. Create `pkg/handoff/handoff_suite_test.go` (`package handoff_test`, same suite shape as above, name `"Handoff Suite"`) and the files below.

3. **Vault write client** (`pkg/handoff/vault.go`):

   ```go
   // VaultWriter reads and writes vault files through the git-rest HTTP API.
   type VaultWriter interface {
       // Exists reports whether path exists in the vault. A 404 is false; any
       // other non-200 response is an error.
       Exists(ctx context.Context, path string) (bool, error)
       // Write creates or replaces path with content.
       Write(ctx context.Context, path string, content []byte) error
   }

   // NewGitRestVaultClient constructs a VaultWriter against baseURL. An empty
   // baseURL yields a client whose operations return a named error.
   func NewGitRestVaultClient(baseURL string) VaultWriter
   ```

   Behaviour:
   - Trim trailing `/` from `baseURL`.
   - If `baseURL` is empty, both methods return `errors.Errorf(ctx, "GIT_REST_URL is required for stage-2 handoff")`.
   - Request URL is `<baseURL>/api/v1/files/<encoded path>` where `<encoded path>` percent-encodes each `/`-separated segment (use `url.PathEscape` per segment joined with `/`; this encodes spaces as `%20` and `%` as `%25`, matching `agent/scripts/vault-read.sh`).
   - Set the header `X-Gateway-Initator: defect-diagnoser-agent`. The header name is the frozen git-rest contract: **deliberately misspelled `Initator`** — do not "correct" it to `Initiator`.
   - `http.Client` timeout 30 seconds; use `http.NewRequestWithContext` so context cancellation propagates.
   - `Exists`: `GET`. `200` → `true, nil`; `404` → `false, nil`; anything else → error naming the endpoint and the HTTP status (e.g. `GET <url>: status 500`). Never include the request body or any secret in the error.
   - `Write`: `POST` with the content bytes, `Content-Type: text/markdown; charset=utf-8`. Any `2xx` → `nil`; anything else → error naming the endpoint and the HTTP status (e.g. `POST <url>: status 500`).
   - Always close the response body; drain/limit any body preview (e.g. `io.LimitReader(resp.Body, 512)`).

   Test `pkg/handoff/vault_test.go` with `httptest.NewServer` (no network): assert `Exists` sends `GET /api/v1/files/<encoded path>` with `X-Gateway-Initator: defect-diagnoser-agent` and maps 200→true, 404→false, 500→error naming the status; assert `Write` sends `POST` with the body and header and returns nil on 200 and an error naming the status on 500; assert an empty base URL returns an error naming `GIT_REST_URL`; assert a path with spaces and `%` is encoded correctly.

4. **Task renderer and identifier** (`pkg/handoff/task.go`):

   ```go
   // TaskIdentifierNamespace is the fixed UUID5 namespace for stage-2 task
   // identifiers. It is a package constant, never generated per run.
   const TaskIdentifierNamespace = "8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88"

   // TaskIdentifier returns the deterministic UUID5 over TaskIdentifierNamespace
   // and the string "defect-spec:<defectID>".
   func TaskIdentifier(defectID string) string

   // TaskPath returns the vault-relative path "25 Tasks/Defect Spec <slug>.md".
   // It returns an error when defectID is empty.
   func TaskPath(defectID string) (string, error)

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
   func BuildTask(ctx context.Context, md *agentlib.Markdown) (Task, error)

   // RenderTask renders the stage-2 task markdown: YAML frontmatter in the
   // pinned order with the title double-quoted, the two copied sections
   // byte-for-byte, then the # Progress line.
   func RenderTask(task Task) []byte
   ```

   **`TaskIdentifier`:** parse `TaskIdentifierNamespace` with `uuid.MustParse` (or `uuid.Parse` and return an error — but the function returns a string; parse the constant once in a package `var` or in the function) and return `uuid.NewSHA1(namespace, []byte("defect-spec:"+defectID)).String()`. The namespace is a package constant, never generated per run.

   **`BuildTask`** reads from `md`:
   - `defect_id` from `md.Frontmatter.String("defect_id")`; missing/empty → error `stage-1 task has no defect_id`.
   - `stage` and `target_vault` from `md.Frontmatter.String(...)`; copy verbatim (may be empty; renderer omits the key when empty).
   - `title` from `md.Frontmatter.String("title")`; if absent/empty use `Defect Spec <slug>` (using `slug.Slug(defect_id)`).
   - `task_identifier` (stage-1) from `md.Frontmatter.String("task_identifier")`; used only in the `# Progress` line.
   - `## Observation` via `md.FindSection("## Observation")`; missing or `strings.TrimSpace(section.Body) == ""` → error naming `## Observation`. Copy `section.Body` verbatim.
   - `## Verdict` via `md.FindSection("## Verdict")`; missing or `strings.TrimSpace(section.Body) == ""` → error naming `## Verdict`. Copy `section.Body` verbatim.
   - `## Plan` via `md.FindSection("## Plan")`; scan its lines for the first line whose `strings.TrimSpace(line)` starts with `head_sha:`; take the remainder, trim whitespace, and strip one pair of matching surrounding `"` or `'` quotes. Missing/empty → error naming `## Plan head_sha`.
   - `TaskIdentifier` = `TaskIdentifier(defect_id)`.
   - `SourceTitle` = the stage-1 `title` frontmatter if non-empty, else the `defect_id`; replace newlines with spaces so the `# Progress` line stays one line.

   **`RenderTask`** emits exactly this shape (frontmatter key order pinned):

   ```
   ---
   task_type: "defect-spec"
   assignee: "defect-spec-agent"
   phase: "planning"
   status: "in_progress"
   defect_id: "<defect_id>"
   stage: "<stage>"
   target_vault: "<target_vault>"
   ref: "<ref>"
   task_identifier: "<task_identifier>"
   title: "<title>"
   ---

   ## Observation

   <ObservationBody>

   ## Verdict

   <VerdictBody>

   # Progress

   - Created from "<SourceTitle>" (<SourceTaskIdentifier>)
   ```

   - Render every string value double-quoted with `strconv.Quote` (YAML double-quoted scalar). This is what makes the `title` safe when it contains `:` (the unquoted-`:` trap) and also stops an untrusted `defect_id` or `ref` from injecting frontmatter lines. Omit `stage` and `target_vault` lines when the value is empty; keep every other key.
   - The `## Observation` and `## Verdict` bodies are written verbatim between the headings; do not trim, re-indent or escape them. `Marshal`-style spacing: heading, blank line, body, blank line.
   - The `# Progress` line is `- Created from "<SourceTitle>" (<SourceTaskIdentifier>)`. If `SourceTaskIdentifier` is empty, render `()`.

   Test `pkg/handoff/task_test.go`:
   - `TaskIdentifier`: same input twice → same string; different inputs → different strings; the result parses as a UUID and `Version() == 5`; `TaskIdentifierNamespace == "8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88"`; the identifier depends on `defect-spec:<defect_id>` (assert two defect ids differ).
   - `TaskPath`: `defect-1` → `25 Tasks/Defect Spec defect-1.md`; `../evil` → `25 Tasks/Defect Spec -evil.md` (stays under `25 Tasks/`); `a/b` → `25 Tasks/Defect Spec a-b.md`; empty → error. Assert the path contains no `..` and no extra `/` beyond `25 Tasks/`.
   - `BuildTask`/`RenderTask` (AC10): build a stage-1 markdown whose frontmatter carries `defect_id: defect-1`, `stage: dev`, `target_vault: personal`, `title: "Checkout: 500s"`, `task_identifier: 11111111-1111-5111-8111-111111111111`, and whose body carries `## Observation`, `## Plan` (`head_sha: abc123`), and `## Verdict` (a fenced yaml block). Assert:
     - parse the rendered stage-2 task with `agentlib.ParseMarkdown` (or `delivery.ParseMarkdownFrontmatter`) and check every frontmatter field: `task_type == "defect-spec"`, `assignee == "defect-spec-agent"`, `phase == "planning"`, `status == "in_progress"`, `defect_id == "defect-1"`, `stage == "dev"`, `target_vault == "personal"`, `ref == "abc123"`, `task_identifier == TaskIdentifier("defect-1")`, `title == "Checkout: 500s"`;
     - the raw content contains `title: "Checkout: 500s"` (the title is quoted; the colon did not break YAML);
     - the `## Observation` and `## Verdict` section bodies (and headings) in the rendered task equal the stage-1 task's bodies byte-for-byte;
     - the content contains `# Progress` and a line naming `Checkout: 500s` and `11111111-1111-5111-8111-111111111111`;
     - a stage-1 task with no `title` frontmatter gets the `Defect Spec <slug>` title;
     - each error path: missing `defect_id`, missing/empty `## Observation`, missing/empty `## Verdict`, missing `## Plan` `head_sha` returns an error naming the missing item;
     - a stage-1 `defect_id` of `../evil` produces a path and content with no `..` and no `/` in the slug.

5. **Handoff step wrapper and write orchestration** (`pkg/handoff/step.go`):

   ```go
   // WriteStage2 builds the stage-2 task from md and writes it through writer.
   // It is a no-op when the derived path already exists.
   func WriteStage2(ctx context.Context, md *agentlib.Markdown, writer VaultWriter) error

   // NewStep wraps inner (the verdict-wrapped ai_review step) so that, when
   // inner reports Done with NextPhase "done", the stage-2 task is written
   // before the result is delivered. A handoff failure returns Status failed
   // with a "> "-prefixed message; the stage-1 task is not completed.
   func NewStep(inner agentlib.Step, writer VaultWriter) agentlib.Step
   ```

   - `WriteStage2`: `BuildTask`, then `TaskPath(task.DefectID)`, then `writer.Exists(ctx, path)`. If `Exists` errors, return it wrapped (naming the path). If it returns true, return `nil` without calling `Write`. Otherwise `writer.Write(ctx, path, RenderTask(task))`; wrap any error naming the path.
   - `NewStep`: `Name` and `ShouldRun` delegate to `inner`. `Run` calls `inner.Run(ctx, md)`; propagate error and nil result. If the inner result is not `Status == Done && NextPhase == "done"`, return it unchanged (so `failed`/`needs_input` and any non-terminal `done` never call the writer). On `Done` + `NextPhase == "done"`, call `WriteStage2`. On error return `&agentlib.Result{Status: agentlib.AgentStatusFailed, Message: verdict.PrefixMessage("stage-2 handoff failed: " + err.Error())}` and `nil` error. On success return the inner result unchanged.

   Test `pkg/handoff/step_test.go` with a hand-written fake `VaultWriter` (files map, `writeCalls`, `existsCalls`, optional `failWrite`/`failExists` errors) and a hand-written fake `agentlib.Step`:
   - inner returns `Done` + `NextPhase "done"` → writer `Write` called once with the derived path and rendered content;
   - a second `Run` with the same markdown (fake now reports `Exists` true) → `Write` call count stays 1;
   - `Write` returns an error → result `Status == Failed`, `Message` every line starts with `> `, and the message contains the write error text;
   - `Exists` returns an error → same failed outcome;
   - inner returns `NeedsInput` or `Failed` → result passes through unchanged and the writer is never called;
   - inner returns `Done` with a non-`"done"` `NextPhase` → writer never called;
   - `BuildTask` error (e.g. missing `head_sha`) → result `Status == Failed` with a prefixed message naming the missing item.

6. **Wire the handoff into the factory** (`pkg/factory/factory.go`):

   - Add a factory constructor:

     ```go
     // CreateVaultWriter builds the git-rest vault writer from the CLAUDE_ENV
     // map. GIT_REST_URL is required; an absent or empty value yields a writer
     // whose operations fail with a named error.
     func CreateVaultWriter(claudeEnv map[string]string) handoff.VaultWriter {
         return handoff.NewGitRestVaultClient(claudeEnv["GIT_REST_URL"])
     }
     ```

   - Change `CreateAgentFromRunner` to take the writer:

     ```go
     func CreateAgentFromRunner(
         runner claudelib.ClaudeRunner,
         agentDir claudelib.AgentDir,
         envContext map[string]string,
         vaultWriter handoff.VaultWriter,
     ) *agentlib.Agent
     ```

     and wrap the ai_review step:

     ```go
     aiReviewStep := claudelib.NewAgentStep(claudelib.AgentStepConfig{...unchanged...})
     wrappedAIReview := verdict.NewAIReviewStep(aiReviewStep, gate)
     wrappedAIReview = handoff.NewStep(wrappedAIReview, vaultWriter)
     ...
     agentlib.NewPhase(domain.TaskPhaseAIReview, wrappedAIReview),
     ```

     Keep the planning and execution wrappers unchanged. `CreateAgentFromRunner` stays pure composition.
   - `CreateAgent` keeps its six-parameter signature and delegates:

     ```go
     return CreateAgentFromRunner(
         CreateClaudeRunner(claudeConfigDir, agentDir, allowedTools, model, claudeEnv),
         agentDir,
         envContext,
         CreateVaultWriter(claudeEnv),
     )
     ```

   - `CreateAgentProvider` keeps its six-parameter signature in this prompt (the stage-2 role is added by a later prompt of this spec) and passes `CreateVaultWriter(claudeEnv)` to `CreateAgentFromRunner`.
   - Update the doc comment on `CreateAgentFromRunner` to mention the vault writer / handoff.

7. **Update existing factory specs for the new seam** (`pkg/factory/diagnoser_dispatch_test.go`, `pkg/factory/phase_chain_test.go`):
   - Add a small hand-written fake `handoff.VaultWriter` in the factory test package (files map, `Write` call count, optional fail error). Do not add a counterfeiter directive.
   - `diagnoser_dispatch_test.go`: update its single `CreateAgentFromRunner` call to pass the fake writer. The planning-phase test never reaches handoff, so the fake's `Write` count must stay 0; assert that.
   - `phase_chain_test.go`: extend `runChain` (or add a `runChainWithWriter` helper) so the real seam receives the fake writer and the helper returns it. Update every existing case's call site so the file compiles. Add the AC2/AC3 assertions:
     - **(a) happy path** now also asserts the fake writer's `Write` call count is 1, the captured path is `25 Tasks/Defect Spec defect-1.md`, and the captured content carries the stage-2 frontmatter (`task_type: defect-spec`, `assignee: defect-spec-agent`, `phase: planning`, `status: in_progress`, `defect_id: defect-1`, `ref` equal to the fixture plan's `head_sha`), the copied `## Observation` and `## Verdict` bodies byte-for-byte, and the `# Progress` line naming the stage-1 title and `task_identifier`. (Extend the base task fixture with `stage`, `target_vault`, `title` and `task_identifier` so the copied fields are non-empty; keep the existing assertions.)
     - **every escalation case (b)–(j)** asserts the fake writer's `Write` call count is 0.
     - **handoff write failure**: add a case with a writer whose `Write` returns an error. Assert the written stage-1 task is not `status: completed`, keeps `assignee: defect-diagnoser-agent`, has `phase: ai_review`, and its `## Failure` contains the write error text. Then re-run a fresh agent (same fixture clone, a healthy writer) from `phase: ai_review` on the written task content with a fake runner returning a passing review, and assert the task ends `status: completed` / `phase: done` and the healthy writer's `Write` count is 1 with the stage-2 task at the expected path. (The `## Failure` present in the task content makes `claude.AgentStep.ShouldRun` re-run the review step, so the retry needs one review response.)

8. **Self-check before finishing.** Re-run `<verification>` and confirm every line passes. Walk AC2, AC3 and AC10 bullet by bullet against your tests and confirm each is actually asserted on the written task / fake writer, not just on a helper. Confirm `main.go` and `cmd/run-task/main.go` still compile unchanged (they are not edited). Confirm the two `CreateAgentFromRunner` call sites in `factory.go` both pass a writer.

</requirements>

<constraints>

- **Reuse, don't import.** The Sentry lane's `pkg/fixagent` is in a different repo. Implement these shapes in this repo with its own types. Do not add a dependency on `agent-sentry-issue-analyzer`.
- **Watcher predicate** (github-dark-factory-watcher origin/master `3c1ec7f`, v0.9.0): PR open + draft; `.dark-factory.yaml` at the head ref; an `approved`-not-`completed` spec under `specs/in-progress/` touched by the PR diff; queued prompts are not a veto. **Do not add a `prompts/in-progress` check** anywhere, and do not write the literal `prompts/in-progress` into `pkg/` or `docs/`.
- **Stage-1 gate rules in `docs/verdict-gate.md` are unchanged.** Do not edit that page and do not change `pkg/verdict` behaviour. Do not add a confidence-threshold knob or a gate opt-out flag.
- **No new Claude prompt.** `pkg/prompts` and the stage-1 prompts are unchanged in this prompt.
- **`GIT_REST_URL`** is the vault write endpoint the binary already receives in `CLAUDE_ENV`; the handoff reads it from there and fails with a named error when unset. The gateway initiator header (`X-Gateway-Initator`, deliberate misspelling) is set; no secret is logged.
- **Untrusted verdict/task text:** `defect_id` is slugged before it becomes a path component (no `..`, no `/`), and the rendered frontmatter double-quotes every string value. The renderer must preserve the two copied sections byte-for-byte.
- **`REPO_ALLOWLIST`, GitHub writer and the stage-2 role belong to later prompts of this spec.** Do not add them here. Do not change `pkg/prompts`, `docs/verdict-gate.md`, `scenarios/`, `README.md` or `CHANGELOG.md`.
- Do NOT change the `github.com/bborbe/agent` module or its version. No `go get` of a new module, no version bump, never `-mod=vendor`. `github.com/google/uuid` is already in `go.mod` (indirect); importing it and letting `go mod tidy` promote it is expected.
- Do NOT commit — dark-factory handles git.
- Existing tests must still pass. The only existing specs that change are the factory specs whose `CreateAgentFromRunner` call gains the writer argument and whose happy-path expectations gain the handoff assertions.

</constraints>

<verification>

Run every line from the repo root. All must pass.

```bash
make test          # new pkg/slug, pkg/handoff and updated pkg/factory suites run here
make precommit     # must exit 0

# new packages exist with one suite each
test -f pkg/slug/slug.go
test -f pkg/slug/slug_suite_test.go
test -f pkg/handoff/vault.go
test -f pkg/handoff/task.go
test -f pkg/handoff/step.go
test -f pkg/handoff/handoff_suite_test.go

# pinned contract strings and header spelling
grep -qF '8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88' pkg/handoff/task.go
grep -qF 'X-Gateway-Initator' pkg/handoff/vault.go
! grep -rqF 'X-Gateway-Initiator' pkg/handoff/
grep -qF 'GIT_REST_URL is required' pkg/handoff/vault.go
grep -qF 'defect-spec:' pkg/handoff/task.go
grep -qF '25 Tasks/Defect Spec ' pkg/handoff/task.go

# the handoff is wired into the factory and the writer is injected at both call sites
grep -qF 'handoff.NewStep' pkg/factory/factory.go
grep -qF 'CreateVaultWriter' pkg/factory/factory.go
test "$(grep -c 'CreateVaultWriter(' pkg/factory/factory.go)" -ge 2

# new code reaches at least 80% statement coverage
go test -mod=mod -coverprofile=/tmp/handoff-cover.out ./pkg/handoff/... ./pkg/slug/...
test "$(go tool cover -func=/tmp/handoff-cover.out | tail -1 | sed -E 's/.* ([0-9]+)\.[0-9]+%/\1/')" -ge 80

# project convention: no fmt.Errorf, no context.Background() in pkg/
! grep -rn 'fmt\.Errorf' pkg/handoff/ pkg/slug/
! grep -rn 'context\.Background()' --include='*.go' --exclude='*_test.go' pkg/handoff/ pkg/slug/

# AC8 invariant: no queued-prompt veto path anywhere
! grep -rq 'prompts/in-progress' pkg/ docs/
```

</verification>
