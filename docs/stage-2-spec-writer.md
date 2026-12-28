# Stage 2 — defect spec writer

Stage 2 of the defect lane turns a completed stage-1 `defect-diagnose` verdict into an approved `kind: bug` spec inside a **draft** pull request that the dark-factory watcher consumes. The role is deterministic Go code — it runs no Claude runner and adds no Claude prompt. The stage-1 rule set (the verdict gate, line guard and heading rule) is unchanged and lives in [`docs/verdict-gate.md`](verdict-gate.md); this page does not repeat or change it.

## Stage-1 handoff

When a stage-1 `defect-diagnose` task passes the `ai_review` verdict gate and the line guard and would complete, the diagnoser writes the stage-2 task to the same vault through the git-rest endpoint taken from `CLAUDE_ENV`'s `GIT_REST_URL` (the `POST /api/v1/files/<path>` endpoint, carrying the `X-Gateway-Initator` header).

- **Path:** `25 Tasks/Defect Spec <defect_id-slug>.md`, in the same vault as the stage-1 task.
- **Slug rule:** the `defect_id` lower-cased with every run of characters outside `[a-z0-9]` collapsed to a single `-`, so no `..` or `/` can enter a vault path, a branch name or a spec path.
- **Task type / assignee:** `task_type: defect-spec`, `assignee: defect-spec-agent`.
- **Body:** `## Observation` and `## Verdict` copied byte-for-byte from the stage-1 task, plus a `# Progress` line naming the stage-1 task's title and `task_identifier`.
- **Idempotency:** a second handoff for an already-existing stage-2 task writes nothing.
- **Failure:** a handoff write failure leaves the stage-1 task **not** completed, keeps its assignee, and writes a `## Failure` naming the write error; a retry with the vault writer healthy completes and creates the stage-2 task.

## Task contract

A stage-2 task is a markdown file with YAML frontmatter and a body:

| Frontmatter field | Value |
|---|---|
| `task_type` | `defect-spec` |
| `assignee` | `defect-spec-agent` |
| `phase` | `planning` |
| `status` | `in_progress` |
| `defect_id` | copied from the stage-1 task |
| `stage` | copied from the stage-1 task (omitted when empty) |
| `target_vault` | copied from the stage-1 task (omitted when empty) |
| `ref` | the stage-1 `## Plan` `head_sha` — the commit the cited `file:line` is verified against |
| `task_identifier` | deterministic UUID5 over the namespace `8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88` and the name `defect-spec:<defect_id>` (a package constant, never generated per run) |
| `title` | the stage-1 title, or `Defect Spec <slug>` when the stage-1 title is empty; always written as a quoted YAML value |

The body carries `## Observation` and `## Verdict` byte-for-byte equal to the stage-1 task's sections, and a `# Progress` line naming the stage-1 task's title and `task_identifier`. Because the `task_identifier` is derived from `defect_id`, the same defect always maps to the same task identifier, task path and spec path.

## Pre-flight checks

Before any GitHub write, the spec writer runs three pre-flight checks in order. The first check that fails decides the outcome and is the only one reported.

1. **Verdict and observation** — `## Verdict` must parse, `confidence` must be exactly `High`, `root_cause`, `recommended_fix` and `repo` must be non-empty, `## Observation` must be non-empty, and the task frontmatter must carry `defect_id` and `task_identifier`. This rejects a missing or malformed verdict, a confidence below `High`, an empty required verdict field, a missing or empty observation, and a task missing its identifiers.
2. **Repository allowlist** — `github.com/<repo>` from the verdict must be admitted by `REPO_ALLOWLIST` (see below). This rejects any repo the operator has not explicitly allowlisted.
3. **`file:line` at `ref`** — the verdict's `file:line` must be a repo-relative `<path>:<positive line>`, `ref` must be present on the task, the cited path must exist at that `ref`, and the file must have at least the cited number of lines. This rejects a missing file, a line beyond the end of the file, and a missing `ref`.

On any failed check the task escalates: the step returns `needs_input`, makes **no** GitHub call, sets `assignee: ""` with `previous_assignee: defect-spec-agent`, leaves `status` and `phase` unchanged, and writes a `## Failure` naming the failed check (every message line is prefixed with `> ` by the binary, matching the stage-1 rule). No spec is written and no pull request is opened.

## `REPO_ALLOWLIST`

`REPO_ALLOWLIST` is set on the `defect-spec-agent` Config's `spec.env`. It is a comma-separated list of **exact** `github.com/owner/repo` entries — no globs and no negations, matched case-sensitively. Whitespace around entries is trimmed and empty entries are dropped. An unset or empty value yields an empty allowlist that refuses every repo. A verdict repo written as `owner/repo` is normalized to `github.com/owner/repo` before matching.

## Spec and pull request

For a task that passes all three pre-flight checks, the writer builds and emits one spec:

- **Spec path:** `specs/in-progress/bug-<defect_id-slug>.md` in the verdict's `repo`.
- **Branch:** `defect-spec/<defect_id-slug>`, created from the repository's default branch when absent.
- **Frontmatter:** `status: approved`, `approved: <injected clock RFC3339 UTC>`, `kind: bug`, and **no** `completed` key. The frontmatter is built only from fixed keys and the injected clock; verdict text is written only into the body, so a verdict cannot forge `status` or `approved`.
- **Body sections:** `## Summary`, `## Problem` (the verdict's `root_cause` verbatim), `## Reproduction` (the `## Observation` text verbatim) and `## Recommended Fix` (the verdict's `recommended_fix` verbatim).
- **Commit:** only the single spec file is committed on the branch (a no-op when the file already has identical content).
- **Pull request:** a **draft** pull request targeting the repository's default branch. Its body names the spec path and carries the line `Task: <stage-2 task_identifier>` (the dark-factory `check-task-link` gate requires this line).

## `## Result` and completion

On success the step writes a `## Result` section recording the defect id, the PR URL, the branch and the spec path, and the task ends `status: completed`, `phase: done`, with any stale `## Failure` removed.

## Idempotency and failure

- The same `defect_id` always derives the same task identifier, task path, spec path and branch.
- A re-run for the same `defect_id` reuses an existing open pull request for the branch: no second PR and no second spec are created.
- A `422` from create-pull-request triggers a lookup of the open PR for the branch and returns its URL instead of failing.
- A GitHub API error (rate limit, 5xx, missing App credential, branch/commit/PR failure) is returned as an error: the step fails, the task is **not** completed, and no `## Result` carrying a PR URL is written.

## GitHub App credentials

The `defect-spec-agent` Config carries the GitHub App credentials in `spec.env`:

| Env var | Purpose |
|---|---|
| `GITHUB_APP_ID` | GitHub App ID (JWT issuer) |
| `GITHUB_APP_INSTALLATION_ID` | App installation ID for the target account |
| `GITHUB_APP_PEM` | App private key PEM |

The App pair carries **Contents read+write**, **Pull requests read+write**, **Metadata read**, and **no Workflows**. A missing credential fails loudly at the API call, naming the missing env var and never echoing a value; no secret is logged. The GitHub client is injectable, so the tests run against a fake client and need no App or network.

## Watcher conditions and operator check

The dark-factory watcher (`github-dark-factory-watcher` v0.9.0, origin/master `3c1ec7f`) picks up a PR only when **all three** conditions hold at the head ref:

1. the PR is open and a draft;
2. `.dark-factory.yaml` exists at the head ref;
3. an `approved`-not-`completed` spec under `specs/in-progress/` is touched by the PR diff.

Queued prompts are **not** a veto — the watcher predicate is exactly these three conditions, and the emitter adds no queued-prompt check.

If the emitted PR is not picked up, check the three conditions:

- inspect the draft flag on the PR;
- `git show <head>:.dark-factory.yaml`;
- `git diff <default-branch>...<branch> --name-only` and look for the spec path.

If a condition fails, fix the emitter, close the PR and re-run the stage-2 task. Never widen the watcher to accept a PR that misses a condition.

## Deployment note

The `defect-spec-agent` Config CRD (assignee `defect-spec-agent`, task type `defect-spec`, with the `GITHUB_APP_*` and `REPO_ALLOWLIST` env vars) is an operator step on the parent task. Without that Config, the created stage-2 task sits at `phase: planning` and no pod spawns.

## Related

- [`docs/verdict-gate.md`](verdict-gate.md) — the stage-1 rule set (unchanged)
- [`docs/observation-scripts.md`](observation-scripts.md) — the read-only observation script contracts
