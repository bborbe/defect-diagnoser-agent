# Defect Diagnoser Agent

**Stage 1 of the defect lane** ([[Defect Lane Task Chain]]). Takes a `task_type: defect-diagnose` task — the operator's `## Observation` of a misbehaving service, with no diagnosis attached — and writes a `## Verdict` with a root cause and a `file:line`, verified against the running system rather than inferred from source.

The same binary also serves **stage 2 — defect spec writer**: after a `confidence: High` diagnosis it creates a `task_type: defect-spec` task for `assignee: defect-spec-agent` and opens a draft pull request with an approved `kind: bug` spec. See [`docs/stage-2-spec-writer.md`](docs/stage-2-spec-writer.md).

- **Input:** `## Observation` (operator's words only — no root cause, component or `file:line`)
- **Output:** `## Verdict` yaml block — `defect_id`, `service`, `repo`, `file:line`, `root_cause`, `recommended_fix`, `evidence`, `confidence`
- **Observes (read-only, in order):** task files → Prometheus (Kubernetes API reads, deferred — see NEXT-DIRECTIONS v2)
- **Escalates** (`needs_input`) instead of guessing when the defect cannot be reproduced or `confidence` is below High

Scaffolded from the `bborbe/agent-claude` template via `/launch-agent` on 2026-09-27; the domain logic below the template scaffolding is not implemented yet.

## How It Works

1. Agent pipeline ([[task/controller]] → Kafka → [[task/executor]]) spawns a K8s Job with the `defect-diagnoser-agent` image.
2. The Job receives `TASK_CONTENT`, `TASK_ID`, `BRANCH`, `ALLOWED_TOOLS`, `MODEL`, etc. via env vars.
3. `main.go` assembles the prompt via `lib/claude` (embedded `workflow.md` + `output-format.md` + task content).
4. Runs `claude --print --output-format stream-json` with the allowed tools.
5. Parses the JSON result and publishes to Kafka via `lib/delivery.KafkaResultDeliverer` (when `TASK_ID` set), or falls back to `NoopResultDeliverer` for local runs.

## Env Vars

| Var | Required | Default | Purpose |
|---|---|---|---|
| `TASK_CONTENT` | yes | — | Raw task markdown |
| `BRANCH` | yes | — | `dev`/`prod` — used as Kafka topic prefix |
| `TASK_ID` | no | — | Required when publishing results via Kafka |
| `MODEL` | no | `sonnet` | `sonnet` or `opus` |
| `ALLOWED_TOOLS` | no | — | Comma-separated Claude tool allowlist (e.g. `Read,Grep,Bash`) |
| `AGENT_DIR` | no | `agent` | Directory containing `.claude/CLAUDE.md` guardrails |
| `CLAUDE_CONFIG_DIR` | no | — | Claude Code OAuth config directory (PVC mount) |
| `ENV_CONTEXT` | no | — | Comma-separated `KEY=VAL` pairs injected into the prompt |
| `CLAUDE_ENV` | no | — | Comma-separated `KEY=VAL` pairs passed to the Claude CLI subprocess |
| `KAFKA_BROKERS` | no | — | Required when `TASK_ID` is set |
| `SENTRY_DSN` | no | — | Error reporting |

## Creating a New Agent

To add a domain-specific agent that reuses this binary:

1. Create a task file in OpenClaw vault with `assignee: claude-agent` (or a new assignee routed to this image via a Config CRD).
2. Mount a PVC or Secret containing the domain-specific `.claude/CLAUDE.md` and any API credentials.
3. Set `ALLOWED_TOOLS` on the Config CRD to the minimum tools the agent needs.
4. Set `ENV_CONTEXT` to inject domain context (e.g. API URLs) into the prompt without modifying the binary.

### Config CRD env pattern

The `Config` CRD's `spec.env` map becomes pod env vars, which `main.go` consumes via struct tags. Generic example (see `k8s/defect-diagnoser-agent-config.yaml` for the real values):

```yaml
spec:
  env:
    ALLOWED_TOOLS: WebSearch,WebFetch,Read,Grep
```

Tune `ALLOWED_TOOLS` per task shape (minimum viable set):

| Task shape | Minimum tools |
|---|---|
| Web research | `WebSearch,WebFetch,Read,Grep` |
| Vault I/O via scripts | `Bash(scripts/vault-read.sh:*),Bash(scripts/vault-write.sh:*),Bash(scripts/vault-list.sh:*),Grep` |
| API query via script | `Bash(scripts/trading-api-read.sh:*),Grep` |
| Code edit | `Read,Write,Edit,Grep,Glob,Bash(go:*),Bash(make:*)` |

Prefer constrained `Bash(path:*)` forms over bare `Bash` to minimize shell attack surface.

### Service → repo mapping

The diagnoser owns no mapping data. The operator supplies one entry per service
through the existing `ENV_CONTEXT` channel, in the form
`service_repo.<service>=<owner>/<repo>` — comma-separated when there is more
than one:

```
ENV_CONTEXT=service_repo.<service>=<owner>/<repo>,service_repo.<other>=<owner>/<repo>
```

Each entry renders into the prompt's `## Environment` section as
`service_repo.<service>: <owner>/<repo>`. A service resolves **only** on an
exact, case-sensitive key match: no fuzzy match, no fallback, and no repo taken
from the model's own knowledge. An unmapped service escalates to the operator
instead of guessing.

This mapping is deliberately **not** committed to this repo's `k8s/` Config —
it is environment-specific operator input. The deterministic rules the binary
enforces on top of it (the verdict block, the gate, the line guard and the
heading rule) are documented in `docs/verdict-gate.md`.

### Claude subprocess env allowlist

`lib/claude/claude-runner.go` strips pod env down to a safe allowlist (`HOME,PATH,USER,TZ,...`) before spawning `claude`, so a variable visible in `kubectl describe pod` can still be absent from the subprocess. Custom env vars (API URLs, credentials) **must** be passed through `CLAUDE_ENV` — a comma-separated `KEY=VALUE` list set on the Config's `spec.env` (or `-claude-env` for a local run) and parsed by both entry points. Don't expect pod env to reach Claude by default.

The observation scripts get their endpoints this way (contract: `docs/observation-scripts.md`):

`CLAUDE_ENV: "GIT_REST_URL=http://vault-obsidian-personal:9090,PROMETHEUS_URL=http://prometheus.monitoring:9090"`

## Local Quick Test

```bash
cd $HOME/code/agent/agent/claude
go run . \
  --task-content "$(cat /path/to/task.md)" \
  --model sonnet \
  --allowed-tools "Read,Write,Edit,Bash,Grep,Glob" \
  --agent-dir agent \
  --branch dev
```

Skips K8s, task controller, task executor, git writeback. Useful for iterating on prompts.

## Links

Admin endpoints:
- Dev: <https://dev.quant.benjamin-borbe.de/admin/defect-diagnoser-agent/setloglevel/3>
- Prod: <https://prod.quant.benjamin-borbe.de/admin/defect-diagnoser-agent/setloglevel/3>

## Related

- [`docs/stage-2-spec-writer.md`](docs/stage-2-spec-writer.md) — stage-2 `defect-spec` task contract, pre-flight checks and draft-PR emission
- `pkg/prompts/` — embedded prompts (`workflow.md`, `output-format.md`)
- `agent/.claude/CLAUDE.md` — default agent guardrails
- `docs/observation-scripts.md` — contract for the read-only observation scripts
- `docs/claude-oauth-setup.md` — seed PVC with Claude Code OAuth credentials
- `lib/claude/` — shared prompt assembly + Claude CLI invocation
- `lib/delivery/` — shared Kafka result publishing
- `task/controller/` — Obsidian→Kafka event source
- `task/executor/` — Kafka→K8s Job spawner
