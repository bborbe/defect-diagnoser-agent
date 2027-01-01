# Changelog

All notable changes to this project will be documented in this file.

Please choose versions by [Semantic Versioning](http://semver.org/).

* MAJOR version when you make incompatible API changes,
* MINOR version when you add functionality in a backwards-compatible manner, and
* PATCH version when you make backwards-compatible bug fixes.

## Unreleased

- chore: update github.com/bborbe/cqrs to v0.6.21, github.com/bborbe/errors to v1.7.5, github.com/bborbe/kafka to v1.31.0, github.com/bborbe/sentry to v1.11.5, github.com/bborbe/service to v1.12.5, github.com/bborbe/vault to v0.13.1, github.com/onsi/ginkgo/v2 to v2.41.1, github.com/onsi/gomega to v1.47.7

## v0.3.4

- fix: inject `libtime.CurrentDateTimeGetter` into the GitHub App client instead of calling `time.Now()`, so the token-refresh path is testable; the factory now receives its clock from `main` instead of constructing one
- fix: normalize a `github.com/owner/repo` verdict repo to `owner/repo` in pre-flight and every GitHub REST path, so an allowlist-admitted hosted-form repo resolves instead of 404ing
- fix: redact the GitHub App PEM and the Anthropic auth token at startup — `bborbe/argument` only recognises `display:"hidden"` and `display:"length"`, so `display:"password"` printed the raw value; both fields now use `display:"length"`
- feat: add the stage-2 spec writer — a High-confidence diagnosis creates a `defect-spec` task and opens a draft PR with an approved `kind: bug` spec; pre-flight failures escalate without a PR
- feat: Wire the stage-2 `defect-spec` role — GitHub App client, spec writer (branch, single-file commit, draft PR with 422 reuse and idempotent re-runs), deterministic stage-2 agent, and the `defect-spec` dispatch route with `GITHUB_APP_*` and `REPO_ALLOWLIST` env wiring
- feat: Add the stage-2 spec builder and pre-flight checks in pkg/specwriter, with exported ParseVerdict and ParseFileLine parsers in pkg/verdict
- feat: Hand off completed High-confidence defect-diagnose tasks to a deterministic stage-2 defect-spec task through the git-rest vault writer
- refactor: switch vault domain types from github.com/bborbe/vault-cli/pkg/domain to github.com/bborbe/vault/pkg/domain and bump github.com/bborbe/agent to v0.159.1

## v0.3.3

- docs: name the new code and vault folders in docs and scenarios

## v0.3.2

- fix(build): bump the build stage from `golang:1.27.4` to `golang:1.27.5` (now mirrored in the private registry) and drop the `GOTOOLCHAIN=auto` workaround.

## v0.3.1

- fix(build): set `GOTOOLCHAIN=auto` in the Dockerfile build stage. `go.mod` declares `go 1.27.5` while the stage pinned `golang:1.27.4`, and the private registry carries no 1.27.5 tag, so every image build since v0.2.4 failed with `go.mod requires go >= 1.27.5 (running go 1.27.4; GOTOOLCHAIN=local)`. `make precommit` and CI never caught it because neither builds the image. Task: 51cfe921-7192-4a9a-8867-2c0a204ed3f4

## v0.3.0

- feat: Add `agent/scripts/repo-clone.sh`, the fourth read-only observation script, cloning a public GitHub repo into the fixed `repos/` directory beside `scripts/` and reporting `clone_path`, `head_sha` and `default_branch` [rejects any reference that is not `owner/name`, resolves the destination with symlinks followed and refuses anything outside `repos/` before git runs or the filesystem is touched, then makes the clone non-writable]
- feat: Wire the observation scripts' endpoints through `CLAUDE_ENV` and align the Config allowlist, image and prose with the four scripts that exist [drops the non-existent `pod-logs.sh` entry, adds `git` to the runtime image, and adds `pkg/scripts/consistency_test.go` to fail `make test` when the allowlist, the scripts on disk and the docs disagree]
- feat: Route `defect-diagnose` tasks to the three-phase diagnoser with the verdict gate and heading rule wrapped around each phase, retire the generic `llm` task type, and document the operator-supplied `service_repo.<service>` mapping [proves the wired chain end to end against a fake model, covering the happy path, confidence escalations, line-guard and `defect_id` rejections, and forged headings in every phase]

## v0.2.5

- chore: update go module dependencies

## v0.2.4

- chore: update Go to 1.27.5 and github.com/bborbe/agent to v0.151.0, github.com/bborbe/cqrs to v0.6.19, github.com/bborbe/errors to v1.7.2, github.com/bborbe/kafka to v1.30.6, github.com/bborbe/sentry to v1.11.3, github.com/bborbe/service to v1.12.3, github.com/bborbe/time to v1.27.31, github.com/bborbe/vault-cli to v0.209.0, github.com/onsi/ginkgo/v2 to v2.36.0, github.com/onsi/gomega to v1.45.0

## v0.2.3

- chore: update go module dependencies

## v0.2.2

- chore: remove orphaned section comments left in `.trivyignore` by the stale-ignore sweep

## v0.2.1

- chore: remove 9 stale vulnerability ignores (withdrawn advisory, module absent from go.mod, or version outside the affected range)
- chore: install Trivy from a pinned release tarball in CI so the job no longer depends on the retired apt-key helper

## v0.2.0

- feat: add a `check-task-link` gate that fails a PR whose body carries no `Task: <task_identifier>` line, and install Trivy from the upstream script so `test` stops failing on the retired keyring helper

## v0.1.5

- chore: bump `ERRCHECK_VERSION` to v1.30.0 and `GOSEC_VERSION` to v2.30.0. The pinned versions could not type-check the Go 1.27 stdlib, and these stay in step with the canonical `tools.env`.

## v0.1.4

- chore: update Go to 1.27.4 and github.com/bborbe/agent to v0.141.1, github.com/bborbe/cqrs to v0.6.16, github.com/bborbe/errors to v1.6.7, github.com/bborbe/kafka to v1.29.14, github.com/bborbe/sentry to v1.10.8, github.com/bborbe/service to v1.11.4, github.com/bborbe/time to v1.27.28, github.com/bborbe/vault-cli to v0.192.4

## v0.1.3

- chore: restate the do-not-merge contract in the gate workflow

## v0.1.2

- chore: update github.com/bborbe/agent to v0.138.0, github.com/bborbe/cqrs to v0.6.15, github.com/bborbe/errors to v1.6.6, github.com/bborbe/kafka to v1.29.11, github.com/bborbe/sentry to v1.10.7, github.com/bborbe/service to v1.11.2, github.com/bborbe/time to v1.27.25, github.com/bborbe/vault-cli to v0.186.1, github.com/onsi/ginkgo/v2 to v2.34.0

## v0.1.1

- chore: update github.com/bborbe/agent to v0.103.1, github.com/bborbe/cqrs to v0.6.12, github.com/bborbe/errors to v1.6.3, github.com/bborbe/kafka to v1.28.3, github.com/bborbe/sentry to v1.10.5, github.com/bborbe/service to v1.11.0, github.com/bborbe/time to v1.27.17, github.com/bborbe/vault-cli to v0.174.1, github.com/onsi/ginkgo/v2 to v2.33.1, github.com/onsi/gomega to v1.44.0, github.com/prometheus/client_golang to v1.25.0

## v0.1.0

- fix: **Go 1.27.2 now passes `make precommit`.** The standalone `errcheck:` and `gosec:` targets are both retired and dropped from `check:`, and both linters now run embedded in golangci-lint, which `.golangci.yml` already enabled. `GOLANGCI_LINT_VERSION` moves v2.13.1 → v2.14.0, the `go` directive and `Dockerfile` move to 1.27.2, and `golang.org/x/net` moves v0.58.0 → v0.60.0. ⚠️ **Neither target was repairable, which is why both are removed rather than repointed.** `go run github.com/kisielk/errcheck@v1.20.0` and `go run github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION)` each build in their **own** module context, pinning a `golang.org/x/tools` reader that stops at export-data version 4 while the 1.27.2 toolchain emits version 5, so each dies with `internal error: package "X" without types was imported` at any `go.mod` directive. Dropping the `@$(ERRCHECK_VERSION)` pin does not rescue it either: `precommit` runs `ensure` → `go mod tidy` first, and tidy strips a require nothing imports. ⚠️ **Coverage is preserved, not traded away.** `.golangci.yml` gains `settings.errcheck.exclude-functions` carrying the retired target's `-ignore '(Close|Write|Fprint)'` list, and `settings.gosec.excludes: [G104]` carrying `-exclude=G104`. The `go` directive bump is load-bearing rather than tidy: it is what clears the nine `stdlib@v1.27.1 -> v1.27.2` advisories that `osv-scanner` reports, and it could not move while the standalone targets ran. Also bumps `osv-scanner` v2.3.1 → v2.6.0: the pinned v2.3.1 panics during call-graph analysis in `golang.org/x/tools@v0.38.0/go/ssa`, and v2.6.0 carries a fixed x/tools.

## v0.0.0

- Initial scaffold from bborbe/agent-claude template via /launch-agent on 2026-09-27
