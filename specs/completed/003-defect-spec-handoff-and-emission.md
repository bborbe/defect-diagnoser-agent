---
status: completed
approved: "2026-12-26T22:53:55Z"
generating: "2026-12-26T22:58:00Z"
prompted: "2026-12-26T23:53:19Z"
verifying: "2026-12-27T01:00:06Z"
completed: "2026-12-27T01:00:11Z"
branch: dark-factory/defect-spec-handoff-and-emission
task: eada1417-a05b-5a22-8765-c782b88c9ce9
---

## Summary

- Close the gap between stage 1 (the diagnoser) and stage 2 (the spec writer) of the defect lane: a `defect-diagnose` task that finishes with a `confidence: High` verdict now creates the stage-2 `defect-spec` task itself, carrying the same `defect_id`, the `## Verdict` verbatim and the `## Observation` verbatim.
- Add the `defect-spec` role to the same binary: a deterministic step that reads the stage-2 task, runs three pre-flight checks, writes a `kind: bug` spec marked `approved` (not `completed`), commits it on a new branch of the verdict's repo, opens a **draft** pull request, and records the `defect_id` and PR URL in the task's `## Result`.
- On any failed pre-flight check the role opens no PR and escalates the task (`assignee: ""`, `previous_assignee`, `## Failure` naming the check), because a draft PR the dark-factory watcher silently ignores is worse than no PR.
- The spec writer reuses the shape already shipped in the Sentry lane (`agent-sentry-issue-analyzer/pkg/fixagent`: `BuildSpec` + a GitHub-API spec writer that opens a draft PR), adapted to the defect-lane input (`## Verdict` without `sentry_issue_id`, `## Reproduction` quoting `## Observation`).

## Problem

The defect lane ends stage 1 at a completed diagnosis task. Nobody turns that task's `## Verdict` into the approved-spec draft PR the dark-factory watcher consumes: today a person writes the spec and opens the PR by hand. The parent goal's SC2 ("The draft PR writes itself") is therefore unmet, and every real defect still pays an operator authoring step.

The watcher's current candidate predicate is three AND-ed conditions at the PR's head SHA — the PR is open and a draft, `.dark-factory.yaml` exists at the head ref, and a spec under `specs/in-progress/*.md` touched by the PR diff carries `approved` set and `completed` unset (`github-dark-factory-watcher` `README.md`, origin/master `3c1ec7f`, v0.9.0). Queued prompts under `prompts/in-progress/*.md` are **not** a veto (commit `5bf4163`, 2026-11-03). A PR that misses any of the three is ignored silently, so emitting one without validating is worse than escalating.

## Goal

A High-confidence `defect-diagnose` verdict becomes a `kind: bug` spec, marked `approved` and not `completed`, in the diff of a draft PR, with no person writing the spec or opening the PR. The stage-2 task records the `defect_id` and the PR URL in its `## Result`. When a pre-flight check fails, the stage-2 task escalates with the failed check named and no PR exists.

## Non-goals

- Changing `github-dark-factory-watcher` or the dark-factory agent. If the emitted PR is not detected, this code conforms to the watcher, not the reverse.
- The Sentry lane (`agent-sentry-issue-analyzer`) and its `sentry-fix-agent`. The shape is reused by copy/adaptation, not by calling into that repo.
- Writing the fix, merging the PR, or marking it ready. The path ends at a draft PR; a human opens it.
- Creating the GitHub App pair or deploying the Config. Those are operator steps tracked on the parent task, not in this repo's code.
- A general service → repo mapping, pod-log reads, replay, or any change to the stage-1 gate rules in `docs/verdict-gate.md`.
- Changing the stage-1 `## Verdict` contract or the stage-1 prompts.

## Acceptance Criteria

Container-executable. Every test runs under `make test` with a fake Claude runner and a fake GitHub client/writer (no network, no real App).

- [ ] **AC1** `make precommit` exits 0. Evidence: exit code.
- [ ] **AC2** Stage-1 handoff — a `defect-diagnose` task that reaches `ai_review` with a valid `confidence: High` verdict and a passing review completes **and** creates exactly one stage-2 task file through the vault write client (a fake in tests). The created file:
  - path is `25 Tasks/Defect Spec <defect_id-slug>.md` (the same vault as the stage-1 task; `<defect_id-slug>` is the same slug rule the spec path uses — lower-cased, every run of non-`[a-z0-9]` collapsed to `-`, so no `..` or `/` can enter a path);
  - frontmatter carries `task_type: defect-spec`, `assignee: defect-spec-agent`, `phase: planning`, `status: in_progress`, `defect_id` equal to the stage-1 task's, `stage` and `target_vault` copied from the stage-1 task, `ref` copied from the stage-1 `## Plan` `head_sha`, `task_identifier` equal to UUID5 over the fixed namespace `8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88` and the string `defect-spec:<defect_id>` (a package constant, never generated per run), and a quoted `title`;
  - body carries `## Observation` and `## Verdict` byte-for-byte equal to the stage-1 task's sections, and a `# Progress` line naming the stage-1 task's title and `task_identifier`.

  Evidence: the fake writer's captured path + content asserted in the test.
- [ ] **AC3** Handoff idempotency and non-firing:
  - the same `(defect_id)` always derives the same `task_identifier` and the same path;
  - a second run of the handoff for an already-created stage-2 task writes nothing (the fake writer's call count stays 1 across both runs);
  - a task that escalates (Medium/Low, failed gate, `## Failure`) never calls the handoff writer;
  - a handoff write failure leaves the stage-1 task **not** completed, keeps the assignee, and writes a `## Failure` naming the write error; a retry with the writer healthy completes and creates the stage-2 task.

  Evidence: test assertions on writer call count, task status and `## Failure`.
- [ ] **AC4** Stage-2 dispatch: `Get("defect-spec")` returns the spec-writer agent; `Get("defect-diagnose")` still returns the diagnoser; `Get("healthcheck")` still returns the liveness agent. The spec-writer agent runs no Claude runner (the fake runner captures zero prompts). Evidence: dispatch assertions.
- [ ] **AC5** Stage-2 happy path — a `defect-spec` task at `phase: planning` carrying a valid `confidence: High` `## Verdict`, a non-empty `## Observation`, and `ref` whose fake GitHub client serves the cited file at that ref with the cited line in range:
  - the spec writer is called once with a spec whose `Repo` is the verdict's `repo` and whose `Path` is `specs/in-progress/bug-<defect_id-slug>.md`;
  - the spec's frontmatter has `status: approved`, `approved` set to the injected clock, `kind: bug`, and **no** `completed` key;
  - the spec body quotes `root_cause` and `recommended_fix` verbatim and quotes the `## Observation` text in its `## Reproduction` section;
  - the PR is created **draft** (`Draft: true`) on a branch derived from the `defect_id`, targeting the repo default branch;
  - the written task has `## Result` naming the `defect_id` and the PR URL the writer returned, and the task ends `status: completed`, `phase: done`, with no `## Failure`.

  Evidence: test assertions on the spec, the PR request and the written task.
- [ ] **AC6** Pre-flight failures — each case returns the `needs_input` status, calls the GitHub writer **zero** times, leaves the task not completed, sets `assignee: ""` with `previous_assignee: defect-spec-agent`, keeps `status` and `phase` unchanged, and writes a `## Failure` naming the failed check:
  - `## Verdict` missing or unparseable;
  - a required field missing (`root_cause`, `recommended_fix` or `repo` empty);
  - `confidence` below `High` (defensive: the gate should already have stopped it);
  - `## Observation` missing or empty (contract violation);
  - `file:line` does not resolve at `ref` (file absent, or line beyond the file's line count);
  - the target `repo` is not admitted by the emission's `REPO_ALLOWLIST`.

  Evidence: test table on returned status, written-task content (`grep -c '## Failure'` is 1, `grep -c 'assignee: ""'` is 1) and writer call count.
- [ ] **AC7** Writer failures: a GitHub API error during branch creation, spec commit or PR creation is returned as an error (the step fails; the task is not completed and no `## Result` with a PR URL is written). Evidence: the returned error, the writer fake's create-PR call count is 0, and the written task contains no PR URL.
- [ ] **AC8** Prompt/docs consistency: `pkg/prompts` has no new Claude prompt for the `defect-spec` role (the role is deterministic); `docs/verdict-gate.md` keeps the gate rules unchanged; `README.md` names the stage-2 role, its `defect-spec` task type and `assignee: defect-spec-agent`, and links `docs/stage-2-spec-writer.md`; `docs/stage-2-spec-writer.md` documents the stage-2 task contract (task type, assignee, `ref`, the three pre-flight checks, `REPO_ALLOWLIST`, `## Result`); `grep -rn 'prompts/in-progress' pkg/ docs/` prints nothing (queued prompts are not a veto). Evidence: grep output and test assertions.
- [ ] **AC9** Scenario and changelog: `scenarios/001-diagnose-one-observed-defect.md` gains the stage-2 expectation (after a High verdict the `defect-spec` task appears); `CHANGELOG.md` has an `## Unreleased` bullet mentioning the stage-2 spec writer. Evidence: grep output.
- [ ] **AC10** `make test` and `make precommit` pass with the new packages; the spec-builder table asserts `status`/`approved`/`kind` and the three body sections for at least two distinct verdict inputs; the pre-flight table asserts the returned status and the `## Failure` text per row; the task-file renderer test asserts the frontmatter fields and the two copied sections byte-for-byte. Evidence: exit codes and the per-case assertions.
- [ ] **AC11** Stage-2 idempotency and forged frontmatter:
  - a second stage-2 run for the same `defect_id` returns the same PR URL and the writer's create-PR fake is called once total;
  - a 422 from create-PR is followed by a lookup of the open PR for the branch and returns its URL (create-PR fake called once, list-PR fake returns the existing PR);
  - a verdict whose body contains `status: completed` or `approved:` still yields a spec whose frontmatter is `status: approved`, `approved` from the injected clock, and no `completed` key;
  - the commit payload contains exactly the one spec path `specs/in-progress/bug-<slug>.md`.

  Evidence: test assertions on PR URL, fake call counts, the spec frontmatter and the commit payload path list.

## Verification

- `make precommit` (AC1)
- `make test` (AC2–AC11)
- `grep -rn 'prompts/in-progress' pkg/ docs/` prints nothing (AC8)
- `grep -n 'defect-spec' README.md` prints at least one line (AC8)
- Scenario `scenarios/001-diagnose-one-observed-defect.md` run by the operator after deploy (it is the only proof the watcher predicate is met against a real PR; its own header defines the pass criteria)

## Assumptions

- The watcher predicate is the three-condition form of `github-dark-factory-watcher` origin/master `3c1ec7f` (v0.9.0): open + draft PR, `.dark-factory.yaml` at the head ref, an `approved`-not-`completed` spec under `specs/in-progress/` in the PR diff; queued prompts are not a veto.
- `GIT_REST_URL` is present in the binary's `CLAUDE_ENV` (the stage-1 Config already sets it) and the git-rest file write endpoint accepts a `POST /api/v1/files/<path>` with the gateway initiator header.
- The GitHub App pair (`Ben's Defect Spec` / `Ben's Defect Spec Dev`) exists on the `defect-spec-agent` Config with Contents read+write, Pull requests read+write, Metadata read and no Workflows; the tests run against a fake client and do not need it.
- The `defect-spec-agent` Config CRD exists (operator step on the parent task); without it the created task sits unstarted at `phase: planning`.
- The clock used for `approved:` is injected (`libtime.CurrentDateTimeGetter`), never read from the wall clock inside the builder.

## Desired Behavior

1. **Handoff on a High verdict.** After the stage-1 `ai_review` step passes the verdict gate and the line guard and the task would complete, the diagnoser creates the stage-2 task through the vault write client (the git-rest file endpoint the agent already reaches via `GIT_REST_URL`, with the gateway initiator header). The stage-2 task carries the same `defect_id`, the same `stage` and `target_vault`, the stage-1 `## Plan`'s `head_sha` as `ref`, and copies `## Observation` and `## Verdict` byte-for-byte. It writes a `# Progress` line naming the stage-1 task's title and `task_identifier`.
2. **Deterministic identifier.** The stage-2 `task_identifier` is UUID5 over a fixed namespace and `defect-spec:<defect_id>`, so the controller dedups it and a retry rewrites the same path with identical content.
3. **Handoff failure is not completion.** A vault write error returns `failed` with a `## Failure` naming the endpoint and status, keeping the assignee for the trigger-count retry; the task is never marked `completed` without its stage-2 task.
4. **Stage-2 role dispatch.** The binary's provider maps `defect-spec` to the spec-writer agent: a deterministic step with no Claude runner. `defect-diagnose`, `healthcheck` and the liveness agent are unchanged.
5. **Pre-flight checks (three, each decidable).** Before any GitHub write:
   - (a) `## Verdict` parses and carries `confidence: High` and the required fields, and `## Observation` is non-empty;
   - (b) the target `repo` is admitted by the emission's `REPO_ALLOWLIST`;
   - (c) `file:line` resolves at `ref`: the cited path exists at that ref and the file has at least the cited line count.

   On any failure: escalate (`needs_input`), no GitHub call, `## Failure` names the failed check.
6. **Spec build.** A `kind: bug` spec whose frontmatter carries `status: approved`, `approved: <injected clock>` and `completed` unset, at `specs/in-progress/bug-<defect_id-slug>.md`. Body sections: `## Summary`, `## Problem` (the verdict's `root_cause` verbatim), `## Reproduction` (the `## Observation` text verbatim), `## Recommended Fix` (the verdict's `recommended_fix` verbatim). The verdict cannot forge `status` or `approved` — they are written by the builder, never copied from the verdict.
7. **Branch, commit, draft PR.** The writer creates the branch (derived from the `defect_id`) when absent, commits only the spec file to it via the GitHub contents API, and creates a **draft** PR to the repo's default branch when none is open for that branch (reusing an existing one on a 422 race). The PR body names the spec path and carries `Task: <stage-2 task_identifier>`. The PR URL is returned.
8. **Result and completion.** The step writes `## Result` with the `defect_id`, the PR URL, the branch and the spec path, and returns `done`; the task ends `status: completed`, `phase: done`, with any stale `## Failure` removed.
9. **Idempotency.** A re-run for the same `defect_id` reuses the existing branch, spec (same path) and open PR, and returns the same URL; it never creates a second PR or a second spec.
10. **No PR on failure.** A failed pre-flight or GitHub API error leaves no draft PR and no `## Result` PR URL.

## Constraints

- **Reuse, don't import.** The Sentry lane's `pkg/fixagent` is in a different repo; this repo implements the same shapes (`Spec`, `BuildSpec`, a GitHub-API spec writer) with its own types, so the two lanes stay independent.
- **GitHub client is injectable.** The writer takes an interface (or a fakeable client) so every test runs without network or an App. The real client is a GitHub App client configured from env (`APP_ID`, `INSTALLATION_ID`, PEM in the Secret) — the same shape as `sentry-fix-agent`.
- **`REPO_ALLOWLIST`** is an env var on the `defect-spec-agent` Config — a comma-separated list of exact `github.com/owner/repo` entries (no globs, no negations); an unset or empty allowlist refuses every repo.
- **`GIT_REST_URL`** is the vault write endpoint the binary already receives in `CLAUDE_ENV`; the handoff reads it from there and fails with a named error when unset.
- **No new Claude prompt.** The `defect-spec` role is deterministic Go code; `pkg/prompts` and the stage-1 prompts are unchanged.
- **Task-file renderer** emits YAML frontmatter with the `title` value quoted (the unquoted-`:` trap) and preserves the two copied sections byte-for-byte.
- **Watcher predicate** (origin/master `3c1ec7f`, v0.9.0): PR open + draft; `.dark-factory.yaml` at the head ref; an `approved`-not-`completed` spec under `specs/in-progress/` touched by the PR diff; queued prompts are not a veto. Do not add a `prompts/in-progress` check.
- **Stage-1 gate rules** in `docs/verdict-gate.md` are unchanged.
- The `github.com/bborbe/agent` module version is unchanged.

## Failure Modes

| Trigger | Expected behavior | Detection | Recovery |
|---|---|---|---|
| Stage-1 vault write fails | `failed` with `## Failure` naming endpoint/status; task not completed; assignee kept | `## Failure` text | Trigger-count retry re-runs ai_review and the handoff |
| Verdict missing/malformed on the stage-2 task | `needs_input`, no GitHub call, `## Failure` names the check | `## Failure` | Operator fixes the task or re-runs stage 1 |
| `## Observation` missing on the stage-2 task | `needs_input` naming the missing section; no spec written | `## Failure` | Operator restores the section from the stage-1 task |
| `file:line` no longer resolves at `ref` | `needs_input` naming the path and line count; no PR | `## Failure` | Operator re-runs stage 1 or updates the verdict |
| Repo not in `REPO_ALLOWLIST` | `needs_input` naming the repo; no PR | `## Failure` | Operator adds the repo to the Config's allowlist (a Config change) |
| GitHub API error (rate limit, 5xx, missing App credential) | Step returns an error; task not completed; no `## Result` PR URL | error / `## Failure` | Retry when the API recovers; a missing credential fails loudly at the API call |
| PR creation race (422) | Reuse the existing open PR for the branch and return its URL | `## Result` PR URL | None needed |
| Same `defect_id` processed twice | Same branch, same spec path, existing PR reused | one PR | None needed |
| Watcher does not pick the PR up | Check the three conditions (open+draft, `.dark-factory.yaml` at head, spec in diff approved-not-completed) | operator check | Inspect the PR's draft flag, `git show <head>:.dark-factory.yaml`, and `git diff <default-branch>...<branch> --name-only` for the spec path; if a check fails, fix the emitter, close the PR, re-run the stage-2 task — never widen the watcher |
| No Config CRD exists for `assignee: defect-spec-agent` | Created task sits unstarted at `phase: planning`, no pod spawns | task never leaves `phase: planning`; no `defect-spec-agent` pod | Operator applies the `defect-spec-agent` Config CRD (operator step on the parent task) |

## Security / Abuse Cases

- The verdict text is untrusted model output: `defect_id` is slugged before it becomes a branch name or a spec path component (no `..`, no `/`), and the spec path is validated to stay inside the repo root.
- The writer only ever writes one file (`specs/in-progress/bug-<slug>.md`) on a new branch and creates a draft PR; it never pushes to the default branch, never edits `.github/workflows/`, and never deletes.
- The GitHub App carries Contents read+write, Pull requests read+write, Metadata read and **no** Workflows; the App pair is per-agent (never borrowed from another agent).
- The vault write endpoint is the same git-rest API the intake uses; the gateway initiator header is set; no secret is logged.

## Suggested Decomposition

| # | Prompt focus | Covers DBs | Covers ACs | Depends on |
|---|---|---|---|---|
| 1 | Stage-1 handoff: task-file renderer, UUID5 identifier, vault write client, hook after a passing `ai_review` | 1, 2, 3 | 2, 3 | — |
| 2 | Stage-2 spec builder and pre-flight checks: spec frontmatter/body, three checks, escalation | 5, 6 | 6, 10 | — |
| 3 | Stage-2 GitHub writer: branch, commit, draft PR, 422 reuse, `REPO_ALLOWLIST`, `## Result`, completion | 7, 8, 9, 10 | 5, 7, 11 | 2 |
| 4 | Dispatch wiring (`defect-spec` → spec-writer agent) | 4 | 4, 10 | 2, 3 |
| 5 | Docs, scenario and changelog updates; prompt-consistency greps; full `make precommit` | 8, 9 | 1, 8, 9 | 1, 2, 3, 4 |

## Do-Nothing Option

The defect lane stays split at a manual authoring step: every real defect still needs a person to write the spec and open the draft PR, so the parent goal's SC2 cannot be met and the goal's end-to-end proof stalls at stage 1.
