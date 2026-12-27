---
status: completed
spec: [003-defect-spec-handoff-and-emission]
summary: Implemented the stage-2 GitHub App client, idempotent spec writer, deterministic defect-spec agent, factory dispatch wiring and env config with 89.6% specwriter coverage and CHANGELOG updated.
execution_id: eada1417-a05b-5a22-8765-c782b88c9ce9-exec-010-spec-003-github-writer-and-dispatch
dark-factory-version: dev
created: "2026-12-27T00:00:00Z"
queued: "2026-12-27T00:29:46Z"
started: "2026-12-27T00:44:31Z"
completed: "2026-12-27T00:58:10Z"
branch: dark-factory/defect-spec-handoff-and-emission
task: eada1417-a05b-5a22-8765-c782b88c9ce9
---

# Stage-2 GitHub writer, deterministic agent and dispatch wiring

<summary>

- A stage-2 task now becomes a real draft pull request on the target repository.
- The branch is derived from the defect id; the only file committed is the approved bug spec under the in-progress specs folder.
- The pull request is opened as a draft against the repository's default branch, and its body names the spec path and carries the task reference line.
- A re-run for the same defect id reuses the existing branch, spec and open pull request and returns the same URL, never creating a second one.
- When the pull request already exists from a race, the writer finds and returns its URL instead of failing.
- A failed pre-flight check escalates the task with no pull request and no branch or commit write.
- A GitHub API error during branch, commit or pull-request creation is returned as an error; the task is not completed and no result with a pull request URL is written.
- A successful run writes the defect id, pull request URL, branch and spec path into the task's result, and the task ends completed and done.
- The binary's dispatch table maps the new `defect-spec` task type to the deterministic spec agent, which runs no Claude model; the existing diagnoser and liveness routes are unchanged.
- The real GitHub client is a GitHub App client configured from environment credentials; tests use a fake client and need no network or App.

</summary>

<objective>

Complete the stage-2 role: implement the GitHub client interface, the real GitHub App client, the spec writer (branch, single-file commit, draft PR, 422 reuse, idempotent re-runs) and the deterministic stage-2 agent step that runs the pre-flight checks, builds the spec, writes the PR, and records the result. Wire the `defect-spec` task type into the binary's dispatch table and read the GitHub App credentials and repository allowlist from the environment.

</objective>

<context>

Read these before writing anything:

- `specs/in-progress/003-defect-spec-handoff-and-emission.md` — the spec this prompt implements. Read `## Desired Behavior` 4, 7, 8, 9 and 10, `## Acceptance Criteria` AC4, AC5, AC6, AC7, AC10 and AC11, `## Failure Modes`, `## Security / Abuse Cases` and `## Constraints`.
- `pkg/specwriter/allowlist.go`, `pkg/specwriter/spec.go`, `pkg/specwriter/preflight.go`, `pkg/specwriter/*_test.go` — **prompt 2's deliverable**. Read `RepoAllowlist`, `ParseRepoAllowlist`, `Admits`, `Spec`, `BuildInput`, `BuildSpec`, `SpecPath`, `BranchName`, `RepoReader`, `Preflight`, `RunPreflight` and the pinned pre-flight messages. If any of them is missing, follow requirement 0.
- `pkg/specwriter/specwriter_suite_test.go` — the suite you extend.
- `pkg/factory/factory.go` — the file you change for dispatch. Read `CreateAgent`, `CreateAgentFromRunner`, `CreateAgentProvider`, `CreateVaultWriter`, `TaskTypeDefectDiagnose`, `serviceName`. Prompt 1 added `CreateVaultWriter` and the fourth `CreateAgentFromRunner` parameter (`vaultWriter handoff.VaultWriter`); keep both.
- `pkg/factory/factory_test.go`, `pkg/factory/diagnoser_dispatch_test.go`, `pkg/factory/factory_suite_test.go` — the existing dispatch specs. `factory_test.go` asserts the accepted-types list `[defect-diagnose healthcheck oauth-probe]`; it changes here. `diagnoser_dispatch_test.go` has three `CreateAgentProvider` calls and one `CreateAgentFromRunner` call.
- `main.go` — the Kafka entry point. It calls `factory.CreateAgentProvider(...)` and already parses `CLAUDE_ENV` / `ENV_CONTEXT`. Add the stage-2 env fields and pass them through. `cmd/run-task/main.go` calls `factory.CreateAgent(...)` (stage-1 only) and is **not** changed; confirm it still compiles.
- `pkg/verdict/parse.go` and `pkg/verdict/step.go` — `ParseVerdict`, `ParseFileLine`, `PrefixMessage`, `Decision`.
- `github.com/bborbe/agent` delivery: `delivery.NewFileResultDeliverer(generator, filePath)` and `delivery.NewPassthroughContentGenerator()`; `delivery.ParseMarkdownFrontmatter(content)`. `agentlib.Agent`, `agentlib.NewAgent`, `agentlib.NewPhase`, `agentlib.NewAgentProvider`, `agentlib.AgentProvider`, `agentlib.Step`, `agentlib.Result`, `agentlib.AgentStatus`, `agentlib.Markdown`, `agentlib.Section`, `agentlib.TaskFrontmatter`.
- `github.com/bborbe/vault/pkg/domain`: `TaskPhasePlanning = "planning"`, `TaskPhaseDone = "done"`.
- `github.com/bborbe/time`: `libtime.CurrentDateTimeGetter` (`Now() DateTime`), `libtime.CurrentDateTimeGetterFunc`, `libtime.NewCurrentDateTime()`, `DateTime.Time()`.
- `github.com/bborbe/errors`: `errors.Errorf`, `errors.Wrapf`, `errors.As`, `errors.Is`.
- `docs/dod.md` — the Definition of Done for this repo.
- `/home/node/.claude/CLAUDE.md` — the container's execution rules.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md` — Ginkgo/Gomega, `DescribeTable`, `httptest`, external test packages.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md` — `github.com/bborbe/errors`; never `fmt.Errorf`, never `context.Background()` inside `pkg/`.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-factory-pattern.md` — `Create*` prefix, zero business logic in a factory.
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-precommit.md` — linter limits that apply to test files too (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, golines max-len 100).
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-time-injection.md` — inject the clock; never read the wall clock inside the step.
- `prompts/completed/006-spec-002-wiring-dispatch-and-docs.md` — house style for dispatch wiring, accepted-types assertions and fake-runner reachability tests.

**Verified facts about the current code and libraries:**

- `agentlib.NewAgent(phases ...agentlib.Phase) *agentlib.Agent`; `agentlib.NewPhase(name domain.TaskPhase, steps ...agentlib.Step) agentlib.Phase`. `Agent.Run(ctx, phaseName domain.TaskPhase, taskContent string, deliverer agentlib.ResultDeliverer) (*agentlib.Result, error)`.
- `agentlib.NewAgentProvider(name string, agents map[agentlib.TaskType]*agentlib.Agent) agentlib.AgentProvider`; `Get` returns `unknown task_type %q for %s; accepted: %v` with the accepted keys sorted. `agentlib.TaskType.Validate(ctx)` accepts `^[a-z0-9-]+$` up to 63 chars.
- `agentlib.Step` is `{Name() string; ShouldRun(ctx, *Markdown) (bool, error); Run(ctx, *Markdown) (*Result, error)}`. `agentlib.Result{Status, NextPhase, Message}`. `AgentStatusDone` = `"done"`, `AgentStatusNeedsInput` = `"needs_input"`, `AgentStatusFailed` = `"failed"`.
- `agentlib.Markdown` has `Frontmatter TaskFrontmatter`, `Sections []Section`; `ReplaceSection(section Section)` replaces or appends; `FindSection(heading string) (*Section, bool)`. `Marshal(ctx)` renders sections as `<heading>\n\n<body>\n`.
- `delivery.NewPassthroughContentGenerator()` (used by `factory.CreateFileResultDeliverer` and `factory.CreateKafkaResultDeliverer`) applies `status`/`phase` from the result, and for `NeedsInput` sets `status: in_progress`, `assignee: ""`, `previous_assignee: <old>`, preserves `phase`, and splices `## Failure` from `result.Message`. For `Done` + `NextPhase: "done"` it sets `status: completed`, `phase: done`. Note: `delivery.SetFrontmatterField(content, "assignee", "")` renders an empty assignee as `assignee: ` (unquoted); parse the frontmatter to assert `assignee == ""`.
- `github.com/bborbe/time`: `DateTime.Time()` returns `time.Time`; `CurrentDateTimeGetterFunc(func() libtime.DateTime)` lets a test pin the clock.
- `pkg/factory/factory.go` currently declares `const serviceName = "defect-diagnoser-agent"` and `const TaskTypeDefectDiagnose agentlib.TaskType = "defect-diagnose"`. `CreateAgentProvider` builds `runner`, `diagnoser` (via `CreateAgentFromRunner`), and `livenessAgent` (via `healthcheck.NewAgent(healthcheck.NewClaudeStep(runner))`) and returns a 3-entry map.
- `main.go`'s `application` struct uses libargument-style tags (`required`, `arg`, `env`, `usage`, `default`, `display`). Existing secret fields use `display:"password"` (see `AnthropicAuthToken`).
- The fleet's GitHub App env names are `GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID` and `GITHUB_APP_PEM` (the PEM is the private key; `envparse` in `github.com/bborbe/agent` redacts keys containing `PEM`). The GitHub REST API base is `https://api.github.com`; GitHub App auth exchanges a short-lived RS256 JWT for an installation access token at `POST /app/installations/<id>/access_tokens`.
- `github.com/google/go-github` is **not** a dependency of this repo. Implement the real client with `net/http`, `crypto/rsa`, `crypto/x509`, `encoding/pem`, `crypto/sha256` and `encoding/base64`; do not add a new module.

**Pinned contracts:**

- Spec path: `specs/in-progress/bug-<slug>.md` (from `spec.SpecPath`).
- Branch: `defect-spec/<slug>` (from `spec.BranchName`).
- PR body:
  ```
  Draft defect spec for <defect_id>.

  Spec: <spec path>
  Task: <stage-2 task_identifier>
  ```
  The `Task: <task_identifier>` line is load-bearing for the dark-factory `check-task-link` gate; keep it on its own line.
- `## Result` body written on success:
  ```
  - **Defect:** <defect_id>
  - **PR:** <pr url>
  - **Branch:** <branch>
  - **Spec:** <spec path>
  ```
- GitHub App env constants: `GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PEM`, `REPO_ALLOWLIST`.

<!-- Open questions for the reviewer — decisions taken here, each with the alternative:

     1. AC7's evidence says "the writer fake's create-PR call count is 0". That holds for
        a branch-creation or commit failure (PR creation is never reached). For a failure
        during PR creation itself the fake's create-PR call count is necessarily 1. This
        prompt tests: branch/commit failure rows assert create-PR count 0; the PR-creation
        failure row asserts create-PR count 1, the returned error, and that the task file
        is unchanged (no `## Result`, no PR URL). Alternative: treat a PR-creation error
        as a non-call — not possible without hiding the call.

     2. Idempotent re-run (AC11) is implemented by calling `FindOpenPR` first; if an open
        PR exists the writer returns its URL without calling `EnsureBranch`, `CommitFile`
        or `CreateDraftPR`. A 422 from `CreateDraftPR` (race) is followed by a second
        `FindOpenPR`. Alternative: always branch+commit and rely on a 422 — that would
        make the fake's create-PR call count 2 on a re-run, contradicting AC11.

     3. `CreateAgentProvider` gains a seventh parameter `stage2Env map[string]string`
        (the GitHub App credentials + `REPO_ALLOWLIST`) and `main.go` builds it from four
        new application fields. `cmd/run-task/main.go` calls `CreateAgent` (stage 1 only)
        and is intentionally not changed; the local CLI does not dispatch the stage-2
        role. Reviewer: confirm the local CLI is out of scope for AC4.

     4. The real GitHub App client is implemented with stdlib `net/http` + RSA JWT (no
        `go-github` dependency). Its token is cached in memory until shortly before
        expiry and is never logged; the PEM is never logged. Tests exercise it with an
        in-process `httptest.Server` through an unexported base-URL seam exposed in
        `export_test.go`; the writer and step tests use a fake `GitHubClient` as the spec
        requires.

     5. The stage-2 step's `BuildSpec` error (after a passing preflight) returns
        `needs_input` with a `preflight build:` prefixed message and no GitHub write. This
        is unreachable through `RunPreflight`'s checks but kept as a defensive branch. -->

</context>

<requirements>

0. **Fail-loud sentinel.** Confirm `pkg/specwriter/spec.go`, `pkg/specwriter/preflight.go`, `pkg/specwriter/allowlist.go` exist and export `BuildSpec`, `BuildInput`, `Spec`, `SpecPath`, `BranchName`, `RepoReader`, `RunPreflight`, `Preflight`, `RepoAllowlist`, `ParseRepoAllowlist`, and that `pkg/factory/factory.go` exports `CreateVaultWriter` and `CreateAgentFromRunner` takes four parameters. If `pkg/specwriter` is missing, stop and report `"status":"failed"` with the message `spec builder and preflight not yet deployed (prompt 2 of spec 003)`. Never report `needs_input` for a missing prerequisite.

1. **GitHub client contract** (`pkg/specwriter/github.go`):

   ```go
   // Env var names read by the stage-2 role.
   const (
       EnvGitHubAppID             = "GITHUB_APP_ID"
       EnvGitHubAppInstallationID = "GITHUB_APP_INSTALLATION_ID"
       EnvGitHubAppPEM            = "GITHUB_APP_PEM"
       EnvRepoAllowlist           = "REPO_ALLOWLIST"
   )

   // DraftPRRequest is the request to open a draft pull request.
   type DraftPRRequest struct {
       Repo   string
       Base   string
       Branch string
       Title  string
       Body   string
       Draft  bool
   }

   // PullRequestExistsError reports that a pull request for the branch already
   // exists (GitHub HTTP 422).
   type PullRequestExistsError struct {
       Repo   string
       Branch string
   }
   func (e *PullRequestExistsError) Error() string

   // GitHubClient is the GitHub API surface the stage-2 role uses. The real
   // implementation is a GitHub App client; tests use a fake.
   type GitHubClient interface {
       RepoReader
       // DefaultBranch returns the repo's default branch name.
       DefaultBranch(ctx context.Context, repo string) (string, error)
       // EnsureBranch creates branch from base when it does not exist; a no-op
       // when the branch already exists.
       EnsureBranch(ctx context.Context, repo, base, branch string) error
       // CommitFile commits content at path on branch. It is a no-op when the
       // file at branch already has identical content. The commit payload
       // contains exactly this one path.
       CommitFile(ctx context.Context, repo, branch, path string, content []byte, message string) error
       // CreateDraftPR opens a draft PR from branch to base. A 422 (PR already
       // exists for the branch) returns *PullRequestExistsError.
       CreateDraftPR(ctx context.Context, req DraftPRRequest) (string, error)
       // FindOpenPR returns the URL of an open PR for branch, or "" when none.
       FindOpenPR(ctx context.Context, repo, branch string) (string, error)
   }
   ```

2. **Spec writer** (`pkg/specwriter/writer.go`):

   ```go
   // Writer emits a spec as a draft pull request in its target repo.
   type Writer interface {
       // WriteSpec creates the branch when absent, commits the spec file, and
       // opens a draft PR to the repo's default branch. It returns the PR URL.
       WriteSpec(ctx context.Context, spec *Spec) (string, error)
   }

   // NewWriter constructs the spec writer from a GitHub client.
   func NewWriter(client GitHubClient) Writer
   ```

   `WriteSpec` flow, in this order:
   1. `url, err := client.FindOpenPR(ctx, spec.Repo, spec.Branch)`. On error → wrap and return. If `url != ""` → return `url, nil` (idempotent reuse: no branch, commit or create call).
   2. `base, err := client.DefaultBranch(ctx, spec.Repo)`. On error → wrap and return.
   3. `client.EnsureBranch(ctx, spec.Repo, base, spec.Branch)`. On error → wrap and return.
   4. `client.CommitFile(ctx, spec.Repo, spec.Branch, spec.Path, spec.Content, "Add defect spec for "+spec.DefectID)`. On error → wrap and return. This is the only commit, and it carries exactly the one spec path.
   5. `url, err = client.CreateDraftPR(ctx, DraftPRRequest{Repo: spec.Repo, Base: base, Branch: spec.Branch, Title: spec.Title, Body: prBody(spec), Draft: true})`.
      - If `errors.As(err, &exists)` where `exists` is `*PullRequestExistsError`: call `client.FindOpenPR(ctx, spec.Repo, spec.Branch)` again; on error → wrap; if the returned URL is empty → return `errors.Errorf(ctx, "pull request for %s exists but no open PR was found", spec.Branch)`; otherwise return that URL.
      - Any other error → wrap and return.
   6. Return the URL.
   - `prBody(spec)` renders exactly the pinned PR body above (blank line after the first line; `Spec:` and `Task:` lines).
   - Never log the spec content, the token or the PEM.

   Test `pkg/specwriter/writer_test.go` with a hand-written fake `GitHubClient` (records every call and its arguments; stores PRs by repo/branch; configurable errors). Cover:
   - happy path: `FindOpenPR` → ""; `DefaultBranch` → "master"; `EnsureBranch` called with `(repo, "master", branch)`; `CommitFile` called once with `(repo, branch, spec.Path, spec.Content)`; `CreateDraftPR` called once with `Draft: true`, `Base: "master"`, `Branch: spec.Branch`, `Body` containing `spec.Path` and `Task: <spec.TaskIdentifier>`; returns the URL; committed paths == `[]string{spec.Path}`.
   - second run: after the first write the fake has an open PR; a second `WriteSpec` returns the same URL and `CreateDraftPR` call count stays 1 and `CommitFile` call count stays 1.
   - 422 race: `FindOpenPR` returns "" on the first call and the existing PR URL after `CreateDraftPR` returns `&PullRequestExistsError{Repo, Branch}`; `CreateDraftPR` call count is 1; `WriteSpec` returns the existing URL.
   - errors: `DefaultBranch`, `EnsureBranch` and `CommitFile` errors are returned and `CreateDraftPR` call count is 0; a non-422 `CreateDraftPR` error is returned and `CreateDraftPR` call count is 1; a 422 followed by `FindOpenPR` returning "" returns an error.

3. **Real GitHub App client** (`pkg/specwriter/github_app.go`):

   ```go
   // NewGitHubAppClient constructs a GitHubClient from the GitHub App env map
   // (GITHUB_APP_ID, GITHUB_APP_INSTALLATION_ID, GITHUB_APP_PEM). A missing
   // credential yields a client whose operations fail with a named error.
   func NewGitHubAppClient(env map[string]string) GitHubClient
   ```

   - Read the three env values. If any is empty, every method returns `errors.Errorf(ctx, "<ENV_NAME> is required")` before any HTTP call (a missing credential fails loudly at the API call, not at construction).
   - `http.Client` timeout 30 seconds; base URL `https://api.github.com`; an unexported constructor `newGitHubAppClient(env map[string]string, baseURL string, httpClient *http.Client)` is the test seam. Add `pkg/specwriter/export_test.go` (`package specwriter`) exposing `NewGitHubAppClientForTest(env map[string]string, baseURL string, httpClient *http.Client) GitHubClient` — test-only, not compiled into production.
   - Auth: parse the PEM (`pem.Decode`, then `x509.ParsePKCS1PrivateKey` with a PKCS8 fallback), build an RS256 JWT (`iss` = app id, `iat` = now-60s, `exp` = now+9m, header `{"alg":"RS256","typ":"JWT"}`), and exchange it at `POST <baseURL>/app/installations/<installationID>/access_tokens` with `Authorization: Bearer <jwt>` and `Accept: application/vnd.github+json`. Cache the returned token until shortly before `expires_at` (e.g. 60 s margin). Never log the PEM, the JWT or the token.
   - Every API request sends `Authorization: Bearer <installation token>`, `Accept: application/vnd.github+json` (override to `application/vnd.github.raw+json` for `FileAtRef`), `X-GitHub-Api-Version: 2022-11-28`, and `Content-Type: application/json` when there is a body. Build URLs by escaping each `/`-separated path segment with `url.PathEscape` and joining with `/` so a branch name like `defect-spec/foo` keeps its slash.
   - `FileAtRef`: `GET /repos/<repo>/contents/<path>?ref=<ref>`; 200 → raw body bytes; any non-2xx → error naming the method, path and status.
   - `DefaultBranch`: `GET /repos/<repo>` → `default_branch`.
   - `EnsureBranch`: `GET /repos/<repo>/git/ref/heads/<base>` → `object.sha`; `GET /repos/<repo>/git/ref/heads/<branch>`; 200 → nil; 404 → `POST /repos/<repo>/git/refs` with `{"ref":"refs/heads/<branch>","sha":"<sha>"}`; 201 → nil; anything else → error naming the status.
   - `CommitFile`: `GET /repos/<repo>/contents/<path>?ref=<branch>`; if 200 and the base64-decoded content equals `content` → return nil (no-op); if 200 otherwise keep the existing `sha`; `PUT /repos/<repo>/contents/<path>` with `{"message": message, "content": base64(content), "branch": branch}` plus `"sha"` when the file exists; 200/201 → nil; else error.
   - `CreateDraftPR`: `POST /repos/<repo>/pulls` with `{"title": req.Title, "head": req.Branch, "base": req.Base, "body": req.Body, "draft": req.Draft}`; 201 → decode `html_url` and return it; 422 → return `&PullRequestExistsError{Repo: req.Repo, Branch: req.Branch}`; other → error naming the status.
   - `FindOpenPR`: `GET /repos/<repo>/pulls?state=open&head=<owner>:<branch>` (query-encode the values); decode the array and return the `html_url` of the first entry whose `head.ref == branch`, or `""`.
   - Error messages name the HTTP method, the endpoint path and the status code; include at most a short body preview (limit 512 bytes); never include the Authorization header or the token.

   Test `pkg/specwriter/github_app_test.go` using `NewGitHubAppClientForTest` with `httptest.NewServer` and a generated RSA key (`rsa.GenerateKey`, PEM-encoded in the test) — no real network:
   - each missing credential (`GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PEM`) returns an error naming that env var and makes no HTTP request;
   - `FileAtRef` performs the token exchange first (`POST /app/installations/<id>/access_tokens`) then `GET /repos/<repo>/contents/<path>?ref=<ref>` with `Accept: application/vnd.github.raw+json` and returns the body;
   - `CreateDraftPR` sends `draft: true` and maps HTTP 422 to `*PullRequestExistsError` (assert with `errors.As`); a 201 returns `html_url`;
   - `EnsureBranch` creates the ref on a 404 head lookup and is a no-op on 200;
   - `CommitFile` skips the PUT when the file at the branch already has identical content and sends the PUT with the existing `sha` when it differs;
   - `FindOpenPR` returns the URL for the matching `head.ref` and `""` for an empty array;
   - `DefaultBranch` returns `default_branch`.
   Keep the server handler assertions strict enough that a wrong method/path/header fails the test.

4. **Deterministic stage-2 agent** (`pkg/specwriter/step.go`):

   ```go
   // NewAgent builds the deterministic stage-2 agent. It registers one phase
   // (planning) with one step and runs no Claude runner.
   func NewAgent(
       client GitHubClient,
       allowlist RepoAllowlist,
       clock libtime.CurrentDateTimeGetter,
   ) *agentlib.Agent
   ```

   - The single step's `Name()` is `"defect-spec"`. `ShouldRun` returns `true, nil` (a re-run must reach the writer so idempotent reuse can return the existing URL).
   - `Run`:
     1. `pf, decision := RunPreflight(ctx, md, s.client, s.allowlist)`. If `decision.Status != agentlib.AgentStatusDone`, return `&agentlib.Result{Status: decision.Status, Message: verdict.PrefixMessage(decision.Message)}, nil` (needs_input; no GitHub write).
     2. `spec, err := BuildSpec(ctx, BuildInput{DefectID: pf.DefectID, TaskIdentifier: pf.TaskIdentifier, Verdict: pf.Verdict, Observation: pf.Observation}, s.clock)`. On error return `&agentlib.Result{Status: agentlib.AgentStatusNeedsInput, Message: verdict.PrefixMessage("preflight build: " + err.Error())}, nil`.
     3. `url, err := NewWriter(s.client).WriteSpec(ctx, spec)`. On error return `nil, errors.Wrapf(ctx, err, "write spec")` — the step fails, the task is not delivered/completed, and no `## Result` with a PR URL is written.
     4. Remove every `## Failure` section from `md.Sections`; `md.ReplaceSection(agentlib.Section{Heading: "## Result", Body: resultBody(spec, url)})` with the pinned `## Result` body (defect id, PR URL, branch, spec path).
     5. Return `&agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: string(domain.TaskPhaseDone)}, nil`.
   - Do not set `md.Frontmatter["phase"]` in the step: on a needs_input the deliverer preserves the task's `planning` phase, and on success the deliverer sets `phase: done`.
   - `NewAgent` returns `agentlib.NewAgent(agentlib.NewPhase(domain.TaskPhasePlanning, step))`.
   - Test `pkg/specwriter/step_test.go` with the shared fake `GitHubClient`, a fixed clock (`libtime.CurrentDateTimeGetterFunc`), and the real `delivery.NewFileResultDeliverer(delivery.NewPassthroughContentGenerator(), taskPath)`:
     - **AC5 happy path:** stage-2 task at `phase: planning` with `defect_id`, `task_identifier`, `ref`, `assignee: defect-spec-agent`, a valid High `## Verdict` and a non-empty `## Observation`; the fake serves the cited file at `ref` with enough lines. Run the agent at `domain.TaskPhasePlanning`. Assert: `CommitFile` called once with `repo == verdict.Repo` and `path == "specs/in-progress/bug-<slug>.md"`; the committed content's frontmatter has `status: approved`, `approved == fixedTime.UTC().Format(time.RFC3339)`, `kind: bug` and no `completed` key; the body contains `root_cause` and `recommended_fix` verbatim and the observation under `## Reproduction`; `CreateDraftPR` request has `Draft: true`, `Base == default branch`, `Branch == "defect-spec/<slug>"`, and `Body` contains the spec path and `Task: <task_identifier>`; the written task's `## Result` contains the defect id, the returned PR URL, the branch and the spec path; the written task ends `status: completed`, `phase: done`, with no `## Failure`.
     - **AC6 integration table:** one row per pre-flight failure case (verdict missing, no yaml block, unparseable yaml, `root_cause` empty, `recommended_fix` empty, `repo` empty, `confidence: Medium`, `confidence: Low`, `## Observation` missing, `## Observation` empty, malformed `file:line`, missing `ref`, file absent, line beyond end, repo not in allowlist, missing `defect_id`, missing `task_identifier`). For each row run the real agent and file deliverer; assert the returned result status is `needs_input`; the writer methods (`DefaultBranch`, `EnsureBranch`, `CommitFile`, `CreateDraftPR`) are called **zero** times; the written task has `status: in_progress`, `phase: planning` (unchanged), parsed `assignee == ""`, parsed `previous_assignee == "defect-spec-agent"`, exactly one `## Failure` section, and the `## Failure` body contains the pinned check prefix and detail. (For the raw `assignee` line use a regex `^assignee: *("")?$` or parse the frontmatter — the file deliverer writes `assignee: `.)
     - **AC7 writer failures:** table over a `DefaultBranch` error, an `EnsureBranch` error, a `CommitFile` error and a non-422 `CreateDraftPR` error. For each: `agent.Run` returns a non-nil error; the task file content is unchanged (no `## Result`, no PR URL, status not completed); `CreateDraftPR` call count is 0 for the first three rows and 1 for the PR-creation row.
     - **AC11 second run:** run the agent twice on the same task content with the same fake client. Both runs return `Done`; both written tasks' `## Result` carry the same PR URL; the fake's `CreateDraftPR` call count is 1 in total; the fake's committed path list is exactly `[]string{"specs/in-progress/bug-<slug>.md"}`.
     - **AC11 forged verdict body:** a stage-2 task whose verdict text contains `status: completed` and `approved: 1999-01-01T00:00:00Z` still yields committed content with frontmatter `status: approved`, `approved` from the fixed clock, and no `completed` key.
     - **AC11 commit payload:** assert the fake recorded exactly the one spec path per successful run.

5. **Dispatch wiring** (`pkg/factory/factory.go`, `main.go`):

   - In `pkg/factory/factory.go`:
     - Add next to `TaskTypeDefectDiagnose`:
       ```go
       // TaskTypeDefectSpec is stage 2 of the defect lane: the deterministic
       // spec writer. It is not exported by github.com/bborbe/agent.
       const TaskTypeDefectSpec agentlib.TaskType = "defect-spec"
       ```
     - Change `CreateAgentProvider` to take a seventh parameter and register the stage-2 agent:

       ```go
       func CreateAgentProvider(
           claudeConfigDir claudelib.ClaudeConfigDir,
           agentDir claudelib.AgentDir,
           allowedTools claudelib.AllowedTools,
           model claudelib.ClaudeModel,
           claudeEnv map[string]string,
           envContext map[string]string,
           stage2Env map[string]string,
       ) agentlib.AgentProvider {
           runner := CreateClaudeRunner(claudeConfigDir, agentDir, allowedTools, model, claudeEnv)
           diagnoser := CreateAgentFromRunner(runner, agentDir, envContext, CreateVaultWriter(claudeEnv))
           livenessAgent := healthcheck.NewAgent(healthcheck.NewClaudeStep(runner))
           stage2Client := specwriter.NewGitHubAppClient(stage2Env)
           stage2Allowlist := specwriter.ParseRepoAllowlist(stage2Env[specwriter.EnvRepoAllowlist])
           specAgent := specwriter.NewAgent(stage2Client, stage2Allowlist, libtime.NewCurrentDateTime())
           return agentlib.NewAgentProvider(serviceName, map[agentlib.TaskType]*agentlib.Agent{
               TaskTypeDefectDiagnose:       diagnoser,
               TaskTypeDefectSpec:           specAgent,
               agentlib.TaskTypeHealthcheck: livenessAgent,
               agentlib.TaskTypeOAuthProbe:  livenessAgent,
           })
       }
       ```

       The map has exactly four entries. Update the doc comment to describe all four routes.
     - Do not change `CreateAgent` (six parameters) or `CreateAgentFromRunner` (four parameters from prompt 1).
   - In `main.go`:
     - Add fields to `application` (tags mirror the existing style):
       ```go
       // Stage-2 (defect-spec) emission: GitHub App credentials and repo allowlist.
       RepoAllowlistRaw        string `required:"false" arg:"repo-allowlist"          env:"REPO_ALLOWLIST"            usage:"Comma-separated github.com/owner/repo allowlist for defect-spec emission"`
       GitHubAppID             string `required:"false" arg:"github-app-id"           env:"GITHUB_APP_ID"             usage:"GitHub App ID for the defect-spec role"`
       GitHubAppInstallationID string `required:"false" arg:"github-app-installation-id" env:"GITHUB_APP_INSTALLATION_ID" usage:"GitHub App installation ID for the defect-spec role"`
       GitHubAppPEM            string `required:"false" arg:"github-app-pem"          env:"GITHUB_APP_PEM"            usage:"GitHub App private key PEM" display:"password"`
       ```
     - Build `stage2Env := map[string]string{specwriter.EnvGitHubAppID: a.GitHubAppID, specwriter.EnvGitHubAppInstallationID: a.GitHubAppInstallationID, specwriter.EnvGitHubAppPEM: a.GitHubAppPEM, specwriter.EnvRepoAllowlist: a.RepoAllowlistRaw}` and pass it as the seventh argument to `factory.CreateAgentProvider`.
     - Never log the PEM; the `display:"password"` tag matches `AnthropicAuthToken`.
   - `cmd/run-task/main.go` is not edited; confirm it still compiles.

6. **Update existing factory specs and add dispatch tests** (`pkg/factory/factory_test.go`, `pkg/factory/diagnoser_dispatch_test.go`):

   - `factory_test.go`: add the seventh `stage2Env` argument (e.g. `map[string]string{}`) to its `CreateAgentProvider` call; change the accepted-types assertion to the literal `[defect-diagnose defect-spec healthcheck oauth-probe]` (the sorted order of the new map's keys). Keep the other assertions.
   - `diagnoser_dispatch_test.go`: add `stage2Env` to its three `CreateAgentProvider` calls. Add:
     - `Get(ctx, factory.TaskTypeDefectSpec)` returns a non-nil agent;
     - `factory.TaskTypeDefectSpec.Validate(ctx)` succeeds (the `^[a-z0-9-]+$` boundary);
     - `Get(ctx, factory.TaskTypeDefectDiagnose)` still returns a non-nil diagnoser and `Get(ctx, agentlib.TaskTypeHealthcheck)` still returns a non-nil liveness agent (existing specs already cover these; keep them);
     - the spec agent runs no Claude runner: construct `specwriter.NewAgent(fakeClient, specwriter.ParseRepoAllowlist(""), clock)` with a fake `GitHubClient` and an `agentmocks.ClaudeRunner` created in the test; run the agent at `domain.TaskPhasePlanning` with a stage-2 task that fails preflight (e.g. missing `## Verdict`) and a `delivery.NewNoopResultDeliverer()`; assert the result status is `needs_input`, the fake GitHub writer methods were called zero times, and the fake Claude runner's `RunCallCount()` is 0.

7. **Self-check before finishing.** Re-run `<verification>` and confirm every line passes. Walk AC4, AC5, AC6, AC7 and AC11 bullet by bullet against your tests and confirm each is actually asserted on the fake client calls, the committed content, the PR request and the written task. Confirm `cmd/run-task/main.go` and `pkg/handoff` are untouched and that `pkg/factory/factory.go`'s `CreateAgentFromRunner` call sites still pass the vault writer.

</requirements>

<constraints>

- **Reuse, don't import.** Implement the GitHub client, writer and stage-2 agent in this repo with its own types. Do not import `agent-sentry-issue-analyzer` and do not add `github.com/google/go-github` or any other new module. Implement the GitHub App client with the standard library.
- **GitHub client is injectable.** The writer and the stage-2 agent take the `GitHubClient` interface; every writer/step test runs against a fake with no network and no App. The real client is a GitHub App client configured from env (`GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PEM`); a missing credential fails loudly at the API call and no secret is logged.
- **`REPO_ALLOWLIST`** is a comma-separated list of exact `github.com/owner/repo` entries (no globs, no negations); an unset or empty allowlist refuses every repo. The env is read in `main.go` and parsed by `specwriter.ParseRepoAllowlist`.
- **No PR on failure.** A failed pre-flight leaves no branch, commit or PR; a GitHub API error leaves no `## Result` with a PR URL and the task is not completed.
- **Writer scope (security):** the writer only ever writes the one spec file `specs/in-progress/bug-<slug>.md` on a new branch derived from the `defect_id`; it never pushes to the default branch, never edits `.github/workflows/`, and never deletes. `defect_id` is slugged before it becomes a branch or path component (no `..`, no `/`).
- **Watcher predicate:** do not add a `prompts/in-progress` check and do not write the literal `prompts/in-progress` into `pkg/` or `docs/`.
- **Stage-1 gate rules in `docs/verdict-gate.md` are unchanged.** Do not edit that page or `pkg/verdict` behaviour. Do not add a confidence-threshold knob or a gate opt-out flag.
- **No new Claude prompt.** `pkg/prompts` is untouched; the `defect-spec` role is deterministic Go code with no Claude runner.
- **Scope.** This prompt changes `pkg/specwriter` (adds `github.go`, `github_app.go`, `writer.go`, `step.go`, `export_test.go` + tests), `pkg/factory/factory.go`, `pkg/factory/factory_test.go`, `pkg/factory/diagnoser_dispatch_test.go` and `main.go`. It does **not** change `pkg/handoff`, `pkg/slug`, `pkg/verdict`, `pkg/prompts`, `cmd/run-task/main.go`, `k8s/`, `README.md`, `CHANGELOG.md`, `scenarios/` or `docs/`.
- Do NOT change the `github.com/bborbe/agent` module or its version. No `go get` of a new module, no version bump, never `-mod=vendor`.
- Do NOT commit — dark-factory handles git.
- Existing tests must still pass. The only existing specs that change are the factory dispatch specs whose `CreateAgentProvider` call gains `stage2Env` and the accepted-types assertion.

</constraints>

<verification>

Run every line from the repo root. All must pass.

```bash
make test          # pkg/specwriter writer/step/github_app tests and pkg/factory dispatch tests run here
make precommit     # must exit 0

# new files exist
test -f pkg/specwriter/github.go
test -f pkg/specwriter/github_app.go
test -f pkg/specwriter/writer.go
test -f pkg/specwriter/step.go
test -f pkg/specwriter/export_test.go

# pinned contracts and wiring
grep -qF 'GITHUB_APP_ID' pkg/specwriter/github.go
grep -qF 'GITHUB_APP_INSTALLATION_ID' pkg/specwriter/github.go
grep -qF 'GITHUB_APP_PEM' pkg/specwriter/github.go
grep -qF 'REPO_ALLOWLIST' pkg/specwriter/github.go
grep -qF 'defect-spec/' pkg/specwriter/spec.go
grep -qE 'Draft: +true' pkg/specwriter/writer.go
grep -qF 'Task:' pkg/specwriter/writer.go
grep -qF 'PullRequestExistsError' pkg/specwriter/writer.go
grep -qF 'TaskTypeDefectSpec' pkg/factory/factory.go
grep -qF 'defect-spec' pkg/factory/factory.go
grep -qF 'stage2Env' pkg/factory/factory.go
grep -qF 'stage2Env' main.go
grep -qF 'REPO_ALLOWLIST' main.go
grep -qF 'GITHUB_APP_PEM' main.go
grep -qF 'display:"password"' main.go

# dispatch table has all four entries and the sorted accepted list is updated in tests
test "$(grep -c 'TaskTypeDefectSpec:' pkg/factory/factory.go)" -ge 1
grep -qF '[defect-diagnose defect-spec healthcheck oauth-probe]' pkg/factory/factory_test.go

# new code reaches at least 80% statement coverage
go test -mod=mod -coverprofile=/tmp/specwriter-cover.out ./pkg/specwriter/...
test "$(go tool cover -func=/tmp/specwriter-cover.out | tail -1 | sed -E 's/.* ([0-9]+)\.[0-9]+%/\1/')" -ge 80

# project conventions
! grep -rn 'fmt\.Errorf' pkg/specwriter/
! grep -rn 'context\.Background()' --include='*.go' --exclude='*_test.go' pkg/specwriter/
! grep -rq 'prompts/in-progress' pkg/ docs/
! grep -qF 'X-Gateway-Secret' pkg/specwriter/
```

</verification>
