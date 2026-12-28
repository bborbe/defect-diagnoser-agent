---
status: completed
spec: [003-defect-spec-handoff-and-emission]
summary: Documented the stage-2 spec writer, updated the scenario and changelog, and passed make test and make precommit
execution_id: eada1417-a05b-5a22-8765-c782b88c9ce9-exec-011-spec-003-docs-scenario-changelog
dark-factory-version: dev
created: "2026-12-27T00:00:00Z"
queued: "2026-12-27T00:37:43Z"
started: "2026-12-27T00:58:10Z"
completed: "2026-12-27T01:00:06Z"
branch: dark-factory/defect-spec-handoff-and-emission
task: eada1417-a05b-5a22-8765-c782b88c9ce9
---

# Document the stage-2 spec writer, update the scenario and changelog, run the full precommit

<summary>

- The project README now names the stage-2 role, its task type and assignee, and links a dedicated stage-2 page.
- A new documentation page describes the stage-2 task contract: what the task carries, the three pre-flight checks, the repository allowlist, the spec that gets written, and the result recorded on success.
- The page explains what happens when a check fails: the task escalates with no pull request and the failed check named.
- The page explains idempotent re-runs, the draft pull-request body's task reference line, and the GitHub App credentials the role needs.
- The page documents the watcher conditions the emitted pull request must meet and the operator check when it is not picked up, without adding a queued-prompt veto.
- The end-to-end scenario now expects the stage-2 task to appear after a High-confidence diagnosis, and (with the stage-2 configuration) a draft pull request to be opened.
- The changelog records the stage-2 spec writer.
- No new Claude prompt is added; the stage-1 rule set page is unchanged.
- The full precommit and test suites pass with the new packages.

</summary>

<objective>

Finish the spec with the operator-facing documentation, the scenario update and the changelog entry, and prove the whole change with `make test` and `make precommit`. The docs must make the stage-2 task contract self-contained for an operator (task shape, pre-flight checks, allowlist, spec and PR shape, result, escalation, idempotency, credentials, watcher conditions) and must not introduce a queued-prompt veto or change the stage-1 gate rules.

</objective>

<context>

Read these before writing anything:

- `specs/in-progress/003-defect-spec-handoff-and-emission.md` — the spec this prompt implements. Read `## Desired Behavior` 1–10, `## Acceptance Criteria` AC1, AC8, AC9 and AC10, `## Failure Modes`, `## Security / Abuse Cases` and `## Constraints`.
- `README.md` — the existing sections (`## How It Works`, `## Env Vars`, `### Config CRD env pattern`, `### Service → repo mapping`, `### Claude subprocess env allowlist`, `## Related`). Add to it rather than restructuring it.
- `docs/verdict-gate.md` — the stage-1 rule set. **Do not edit it.** The new page links it; it does not repeat or change its rules.
- `docs/observation-scripts.md` and `docs/claude-oauth-setup.md` — the existing docs style and the `CLAUDE_ENV` explanation.
- `docs/dod.md` — the Definition of Done (documentation and scenario updates are required for a new integration seam).
- `scenarios/001-diagnose-one-observed-defect.md` — the existing scenario. It currently covers only stage 1. Extend it with the stage-2 expectation; do not rewrite its stage-1 steps.
- `CHANGELOG.md` — the existing `## Unreleased` section at the top (currently one `refactor:` bullet). Append one `feat:` bullet; do not create a second `## Unreleased` heading.
- `k8s/defect-diagnoser-agent-config.yaml` — the stage-1 Config CRD (read only; the `defect-spec-agent` Config is an operator step on the parent task, not created here).
- `pkg/specwriter/`, `pkg/handoff/`, `pkg/factory/factory.go`, `main.go` — **prompts 1–3's deliverables**. Read them to describe the real behaviour accurately (do not document a behaviour that is not implemented).
- `/home/node/.claude/CLAUDE.md` — the container's execution rules.
- `/home/node/.claude/plugins/marketplaces/coding/docs/changelog-guide.md` — entry format and the required `feat:` / `fix:` prefix.
- `/home/node/.claude/plugins/marketplaces/coding/docs/documentation-guide.md` — documentation conventions.
- `/home/node/.claude/plugins/marketplaces/coding/docs/readme-guide.md` — README conventions.
- `/home/node/.claude/plugins/marketplaces/dark-factory/docs/rules/scenario-writing.md` — scenario conventions (this prompt updates the existing scenario; it does not add a new one).

**Facts to document (verified against prompts 1–3 and the current code):**

- Stage-1 handoff: after `ai_review` passes the verdict gate and the line guard, the diagnoser writes the stage-2 task to the same vault at `25 Tasks/Defect Spec <defect_id-slug>.md` through the git-rest endpoint from `CLAUDE_ENV`'s `GIT_REST_URL` (with the `X-Gateway-Initator` header). The slug is lower-cased with every run of non-`[a-z0-9]` collapsed to `-`. The task frontmatter carries `task_type: defect-spec`, `assignee: defect-spec-agent`, `phase: planning`, `status: in_progress`, `defect_id`, `stage`, `target_vault`, `ref` (the stage-1 `## Plan` `head_sha`), a deterministic UUID5 `task_identifier` (namespace `8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88`, name `defect-spec:<defect_id>`) and a quoted `title`. The body copies `## Observation` and `## Verdict` byte-for-byte and adds a `# Progress` line naming the stage-1 task's title and `task_identifier`. A second handoff writes nothing when the stage-2 task exists; a handoff write failure leaves the stage-1 task incomplete with a `## Failure` naming the write error.
- Stage-2 pre-flight checks (three, in order): (a) `## Verdict` parses, `confidence` is `High`, `root_cause`/`recommended_fix`/`repo` are non-empty, `## Observation` is non-empty, and the task has `defect_id`/`task_identifier`; (b) `github.com/<repo>` is admitted by `REPO_ALLOWLIST`; (c) `file:line` resolves at `ref` (the path exists at that ref and the file has at least the cited line count).
- `REPO_ALLOWLIST` is a comma-separated list of exact `github.com/owner/repo` entries (no globs, no negations); an unset or empty value refuses every repo. It is set on the `defect-spec-agent` Config's `spec.env`.
- On any failed check the task returns `needs_input`: no GitHub call, `assignee: ""`, `previous_assignee: defect-spec-agent`, `status`/`phase` unchanged, and a `## Failure` naming the failed check.
- Spec output: path `specs/in-progress/bug-<defect_id-slug>.md`, branch `defect-spec/<defect_id-slug>`, frontmatter `status: approved`, `approved: <injected clock RFC3339 UTC>`, `kind: bug` and **no** `completed` key; body sections `## Summary`, `## Problem` (the verdict's `root_cause` verbatim), `## Reproduction` (the `## Observation` text verbatim) and `## Recommended Fix` (the verdict's `recommended_fix` verbatim). The verdict text cannot forge the spec frontmatter.
- The writer creates the branch when absent, commits only the spec file, and opens a **draft** pull request to the repository's default branch. The PR body names the spec path and carries `Task: <stage-2 task_identifier>` (the dark-factory `check-task-link` gate requires this line). On success the step writes `## Result` (defect id, PR URL, branch, spec path) and the task ends `status: completed`, `phase: done`, with any stale `## Failure` removed.
- Idempotency: the same `defect_id` derives the same task identifier, path and branch; a re-run reuses an existing open PR (no second PR, no second spec); a 422 from create-PR triggers a lookup of the open PR for the branch and returns its URL. A GitHub API error is returned as an error; the task is not completed and no `## Result` with a PR URL is written.
- GitHub App credentials: `GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PEM` on the `defect-spec-agent` Config (the App pair has Contents read+write, Pull requests read+write, Metadata read and no Workflows; a missing credential fails loudly at the API call). The GitHub client is injectable; tests use a fake and need no App or network.
- Watcher predicate (github-dark-factory-watcher v0.9.0, origin/master `3c1ec7f`): PR open + draft; `.dark-factory.yaml` exists at the head ref; an `approved`-not-`completed` spec under `specs/in-progress/` is touched by the PR diff. Queued prompts are **not** a veto. Operator check when the PR is not picked up: inspect the draft flag, `git show <head>:.dark-factory.yaml`, and `git diff <default-branch>...<branch> --name-only` for the spec path; if a condition fails, fix the emitter, close the PR and re-run the stage-2 task — never widen the watcher.
- Without a `defect-spec-agent` Config CRD the created task sits at `phase: planning` and no pod spawns; applying the Config is an operator step on the parent task.
- The `defect-spec` role is deterministic Go code; no new Claude prompt is added.

<!-- Open questions for the reviewer:

     1. The README currently opens with "**Stage 1 of the defect lane**". This prompt
        adds a stage-2 section and may adjust that opening sentence to mention both
        stages; the rest of the README structure is left alone.
     2. The scenario update adds the stage-2 task expectation unconditionally and the
        draft-PR expectation conditional on the `defect-spec-agent` Config being applied
        (that Config is an operator step on the parent task). Reviewer: confirm the
        conditional wording is acceptable; the alternative is a separate stage-2 scenario,
        which the spec's AC9 does not ask for. -->

</context>

<requirements>

1. **README — name the stage-2 role and link the new page.** In `README.md`:
   - Add a section (e.g. `## Stage 2 — defect spec writer`) that names the stage-2 role, the `defect-spec` task type, `assignee: defect-spec-agent`, and links `docs/stage-2-spec-writer.md` (a line containing the literal `docs/stage-2-spec-writer.md`).
   - Keep the existing sections and their content intact. Do not add `prompts/in-progress` (queued prompts are not a veto) and do not re-introduce a pod-log mention.
   - Optionally adjust the opening sentence that currently says "**Stage 1 of the defect lane**" to mention both stages; keep the rest of the intro.

2. **New `docs/stage-2-spec-writer.md`.** Document the stage-2 task contract (every item in the facts list above), with these sections at minimum:
   - **Task contract:** task type `defect-spec`, assignee `defect-spec-agent`, `phase: planning`, `status: in_progress`, `defect_id`, `stage`, `target_vault`, `ref` (the stage-1 `## Plan` `head_sha`), the deterministic `task_identifier` (UUID5, namespace `8c3f7a52-1b64-4d9e-9a0e-2f5d7c1b4e88`, name `defect-spec:<defect_id>`), quoted `title`, and the body (`## Observation`, `## Verdict` copied byte-for-byte, `# Progress`).
   - **Pre-flight checks:** the three checks in order (verdict+observation, repo allowlist, `file:line` at `ref`), what each rejects, and the escalation outcome (`needs_input`, `assignee: ""`, `previous_assignee: defect-spec-agent`, `status`/`phase` unchanged, `## Failure` naming the check, no GitHub write).
   - **`REPO_ALLOWLIST`:** comma-separated exact `github.com/owner/repo` entries, no globs/negations, unset/empty refuses every repo, set on the `defect-spec-agent` Config.
   - **Spec and pull request:** spec path `specs/in-progress/bug-<slug>.md`, branch `defect-spec/<slug>`, frontmatter `status: approved` / `approved` (injected clock) / `kind: bug` / no `completed`, the four body sections, the draft PR to the default branch, the PR body's spec path and `Task: <task_identifier>` line, and that only the one spec file is committed.
   - **`## Result` and completion:** the result records the defect id, PR URL, branch and spec path; the task ends `status: completed`, `phase: done`, stale `## Failure` removed.
   - **Idempotency and failure:** same `defect_id` → same identifier/path/branch; re-run reuses the open PR; 422 race reuses the existing PR; GitHub API error is returned, the task is not completed and no `## Result` PR URL is written.
   - **GitHub App credentials:** `GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PEM`; App permissions (Contents read+write, Pull requests read+write, Metadata read, no Workflows); missing credential fails loudly at the API call; no secret is logged; the client is injectable and tests use a fake.
   - **Watcher conditions and operator check:** the three-condition watcher predicate (open + draft, `.dark-factory.yaml` at the head ref, approved-not-completed spec under `specs/in-progress/` in the diff); queued prompts are **not** a veto; the operator check when the PR is not picked up (draft flag, `git show <head>:.dark-factory.yaml`, `git diff <default-branch>...<branch> --name-only`, then fix the emitter/close/re-run — never widen the watcher).
   - **Deployment note:** the `defect-spec-agent` Config CRD is an operator step; without it the created task sits at `phase: planning` and no pod spawns.
   - Link `docs/verdict-gate.md` for the stage-1 rule set (do not repeat or change those rules). Do not write the literal `prompts/in-progress` anywhere in the page. The page must be self-contained for an operator and match the implemented behaviour (read `pkg/handoff`, `pkg/specwriter`, `pkg/factory` before writing).

3. **Update `scenarios/001-diagnose-one-observed-defect.md`** (AC9):
   - In **Acceptance**, add that after a High-confidence verdict the stage-2 `defect-spec` task appears.
   - Add a step (after the stage-1 task verification) that observes the stage-2 task file `25 Tasks/Defect Spec <defect_id-slug>.md`: frontmatter `task_type: defect-spec`, `assignee: defect-spec-agent`, `phase: planning`, `status: in_progress`, `defect_id`, `stage`, `target_vault`, `ref` equal to the stage-1 `## Plan` `head_sha`, the deterministic `task_identifier`, a quoted `title`; body with `## Observation` and `## Verdict` copied byte-for-byte and the `# Progress` line. Add that, when the `defect-spec-agent` Config is applied, the stage-2 role runs and opens a **draft** pull request on the verdict's repo with `specs/in-progress/bug-<defect_id-slug>.md` marked `status: approved`, `kind: bug`, no `completed`, and the stage-2 task's `## Result` naming the PR URL.
   - In **Pass criteria**, add checkboxes for the stage-2 task appearing, and (when the stage-2 Config exists) the draft PR meeting the three watcher conditions (open + draft, `.dark-factory.yaml` at the head ref, approved-not-completed spec under `specs/in-progress/` in the diff; queued prompts are not a veto).
   - Keep the existing stage-1 steps and pass criteria. Do not write the literal `prompts/in-progress`.

4. **CHANGELOG.** Append one `feat:` bullet to the existing `## Unreleased` section of `CHANGELOG.md` (do not create a second `## Unreleased` heading) mentioning the stage-2 spec writer. Follow `changelog-guide.md`: `feat:` prefix, describe the behaviour, no file list, no prompt filename, no verification steps. Example: `- feat: add the stage-2 spec writer — a High-confidence diagnosis creates a \`defect-spec\` task and opens a draft PR with an approved \`kind: bug\` spec; pre-flight failures escalate without a PR`.

5. **Confirm the invariants (AC8):**
   - `pkg/prompts` has no new Claude prompt: `ls pkg/prompts/*.md` still lists exactly the four existing prompt files (`planning.md`, `execution.md`, `ai_review.md`, `output-format.md`). Do not edit `pkg/prompts`.
   - `docs/verdict-gate.md` is unchanged; do not edit it.
   - `grep -rn 'prompts/in-progress' pkg/ docs/` prints nothing. (Also keep it out of `README.md` and `scenarios/`.)
   - `README.md` names the stage-2 role, `defect-spec` task type and `assignee: defect-spec-agent`, and links `docs/stage-2-spec-writer.md`.

6. **Run the full suite.** Run `make test` and `make precommit` and confirm both pass (AC1, AC10). If `make precommit` reports a formatting/lint issue in code from prompts 1–3 (e.g. gofmt, goimports, golines, go mod tidy), fix it; do not change behaviour or weaken a test.

7. **Self-check before finishing.** Re-run `<verification>` and confirm every line passes. Walk AC1, AC8 and AC9 bullet by bullet against the docs, scenario and changelog. Confirm `docs/verdict-gate.md` and `pkg/prompts/` are untouched and that no new file contains the literal `prompts/in-progress`.

</requirements>

<constraints>

- **No queued-prompt veto.** Do not add a `prompts/in-progress` check anywhere and do not write the literal `prompts/in-progress` into `pkg/`, `docs/`, `README.md` or `scenarios/`. The watcher's predicate is the three-condition form; queued prompts are not a veto.
- **Stage-1 gate rules in `docs/verdict-gate.md` are unchanged.** Do not edit that page.
- **No new Claude prompt.** `pkg/prompts` is untouched; the `defect-spec` role is deterministic Go code.
- **Non-goals:** do not change `github-dark-factory-watcher` or the dark-factory agent; do not write the fix, merge the PR or mark it ready; do not create the GitHub App pair or the `defect-spec-agent` Config CRD (operator steps on the parent task); do not add a general service→repo mapping or pod-log reads.
- **Do not change the `github.com/bborbe/agent` module or its version.** No `go get`, no version bump, never `-mod=vendor`.
- **Scope.** This prompt edits `README.md`, adds `docs/stage-2-spec-writer.md`, edits `scenarios/001-diagnose-one-observed-defect.md` and `CHANGELOG.md`. It may fix formatting/lint issues surfaced by `make precommit` in code from prompts 1–3, but must not change behaviour or weaken tests. Do not edit `pkg/verdict`, `pkg/prompts`, `docs/verdict-gate.md`, `docs/observation-scripts.md`, `k8s/` or `cmd/run-task/main.go`.
- **Prompts 1–3 of this spec must have landed first.** If `pkg/handoff`, `pkg/specwriter` or the `defect-spec` dispatch entry is missing, stop and report `"status":"failed"` naming the missing prompt. Never report `needs_input`.
- Do NOT commit — dark-factory handles git.
- Existing tests must still pass.

</constraints>

<verification>

Run every line from the repo root. All must pass.

```bash
make test          # full suite including pkg/slug, pkg/handoff, pkg/specwriter, pkg/factory
make precommit     # AC1 — must exit 0

# AC8 — README names the stage-2 role, task type and assignee, and links the new page
test "$(grep -c 'defect-spec' README.md)" -ge 1
test "$(grep -c 'defect-spec-agent' README.md)" -ge 1
test "$(grep -c 'docs/stage-2-spec-writer.md' README.md)" -ge 1

# AC8 — the stage-2 doc documents the contract items
test -f docs/stage-2-spec-writer.md
test "$(grep -c 'REPO_ALLOWLIST' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c '## Result' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'ref' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'pre-flight' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'allowlist' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'file:line' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'defect-spec' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'defect-spec-agent' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'docs/verdict-gate.md' docs/stage-2-spec-writer.md)" -ge 1
test "$(grep -c 'Task: ' docs/stage-2-spec-writer.md)" -ge 1

# AC8 — no queued-prompt veto anywhere
! grep -rq 'prompts/in-progress' pkg/ docs/
! grep -q 'prompts/in-progress' README.md
! grep -q 'prompts/in-progress' scenarios/001-diagnose-one-observed-defect.md

# AC8 — no new Claude prompt; the stage-1 rule set is unchanged
test "$(ls pkg/prompts/*.md | wc -l | tr -d ' ')" = "4"
test -f pkg/prompts/planning.md
test -f pkg/prompts/execution.md
test -f pkg/prompts/ai_review.md
test -f pkg/prompts/output-format.md
grep -qF 'Verdict gate — rules a–k' docs/verdict-gate.md
grep -qF '| k |' docs/verdict-gate.md

# AC9 — scenario and changelog
test "$(grep -c 'defect-spec' scenarios/001-diagnose-one-observed-defect.md)" -ge 1
test "$(grep -c 'Defect Spec' scenarios/001-diagnose-one-observed-defect.md)" -ge 1
test "$(grep -c 'draft' scenarios/001-diagnose-one-observed-defect.md)" -ge 1
test "$(grep -c 'stage-2 spec writer' CHANGELOG.md)" -ge 1
test "$(grep -c '^## Unreleased' CHANGELOG.md)" = "1"
```

</verification>
