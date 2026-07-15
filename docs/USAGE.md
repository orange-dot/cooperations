# Cooperations Usage

See [STATUS.md](STATUS.md) for the implementation matrix. This document focuses on the supported runtime paths and the current user-facing contract.

## Prerequisites

- Linux with bash
- Go 1.24+
- Installed `codex` CLI

The repository does not manage provider API keys directly and does not use the OpenAI API. Authenticate `codex` with its own CLI setup flow before running real tasks.

## Build

```bash
cp .env.example .env
go build -o coop ./cmd/coop
```

## Configurable Flow Model

Every run resolves through four inputs:

- `flow`: workflow graph and step types
- `execution profile`: sandbox posture, capabilities, retry/parallel defaults, and executor posture
- `project policy`: role-to-provider/model choices plus privileged execution rules
- `task file`: task description, inputs, and optional seeded approvals

Built-in presets:

- flows: `software_patch`, `recon_assessment`, `incident_triage`
- profiles: `default_workspace_write`, `recon_conservative`, `incident_conservative`
- project policy: `default_local`

Project-local overrides are discovered in either root:

- `cooperations/`
- `.cooperations/`

Supported override paths:

- `cooperations/flows/<id>.yaml`
- `cooperations/profiles/<id>.yaml`
- `cooperations/project-policy.yaml`
- `.cooperations/flows/<id>.yaml`
- `.cooperations/profiles/<id>.yaml`
- `.cooperations/project-policy.yaml`

## Flow Discovery Commands

### `flows list`

List built-in flows, execution profiles, and detected local overrides.

```bash
coop flows list
coop flows list --json
```

Human-readable output is the default. `--json` prints the full catalog with source and path metadata.

### `flows show`

Show a resolved flow, execution profile, or project policy.

```bash
coop flows show software_patch
coop flows show --profile default_workspace_write
coop flows show --policy default_local
coop flows show software_patch --json
```

`flows show` resolves the selected config the same way runtime execution does, so local overrides are reflected in the result.

### `flows validate`

Validate a flow/profile/policy/task bundle before execution.

```bash
coop flows validate --task-file examples/configurable-flows/software_patch.task.yaml
coop flows validate --workflow incident_triage --sandbox read-only "summarize the incident"
coop flows validate --task-file examples/configurable-flows/recon_assessment.task.yaml --probe
coop flows validate --task-file examples/configurable-flows/software_patch.task.yaml --json
```

Default validation is safe local-first preflight. It checks:

- config resolution
- schema and state-graph integrity
- flow/profile/policy compatibility
- sandbox and capability posture
- local executor availability on `PATH`
- whether the selected flow uses `approval` or `mcp` states and what runtime support currently exists

`--probe` adds deeper local executor probes. Today that means local binary readiness checks, not synthetic backend auth or fake MCP success.

Validation exits non-zero when the overall result is `FAIL`. `WARN` still exits zero and is intended for truthful but non-blocking signals.

### `flows generate-task`

Generate a starter YAML task file for a flow.

```bash
coop flows generate-task --workflow software_patch
coop flows generate-task --workflow incident_triage --seed-approval approve
coop flows generate-task --workflow software_patch --output /tmp/software_patch.task.yaml
```

The generated shape matches the runtime task contract and is a convenient way to seed examples or local project automation.

## Core Runtime Commands

### `run`

Execute a task through the resolved workflow.

```bash
coop run [task] [flags]
```

Flags:

- `--workflow`: select flow preset or flow YAML path
- `--profile`: select execution profile or profile YAML path
- `--policy`: select project policy or policy YAML path
- `--task-file`: load a structured task request from JSON or YAML
- `--sandbox`: sandbox mode for the task
- `--capability`: repeatable task-scoped capability reference
- `--dry-run`: preview the resolved flow/profile/policy without executing
- `--verbose`, `-v`: show detailed output
- `--max-cycles`: override max review cycles
- `--output`, `-o`: write generated code to a file

Supported sandbox modes:

- `read-only`
- `workspace-write`
- `danger-full-access`

Supported capability references:

- `plugin:<name>`
- `plugin_skill:<plugin>:<skill>`
- `skill:<name>`

Examples:

```bash
coop run --dry-run --task-file examples/configurable-flows/software_patch.task.yaml
coop run --sandbox workspace-write "implement a health check endpoint"
coop run --task-file examples/configurable-flows/software_patch.task.yaml
coop run --task-file examples/configurable-flows/software_patch.seeded-approval.task.yaml
coop run --task-file examples/feature-request.yaml --capability skill:playwright
```

`run --dry-run` prints the resolved `flow`, `profile`, `policy`, `sandbox`, start state, start role, and effective capabilities.

Real runs fail closed if:

- no sandbox is provided after task/profile resolution
- a capability reference is malformed
- a requested capability is not available locally
- the selected flow requires runtime support that is not wired, such as the current default `mcp` executor path

### `status`

Show the most recent task or a specific task.

```bash
coop status
coop status <task_id>
```

`status` shows task description, selected flow/profile/policy, sandbox, and recorded capabilities. Handoff details include model, effort, sandbox, token usage, and step metadata when available.

### `history`

List recent task history.

```bash
coop history
coop history --limit=20
```

`history` includes sandbox and capability references when present.

## Task File Format

JSON and YAML task files are supported. The primary shape is:

```yaml
description: Implement a health check endpoint and summarize the change.
flow: software_patch
profile: default_workspace_write
policy: default_local
sandbox: workspace-write
capabilities:
  - skill:playwright
inputs:
  incident_id: INC-1042
approvals:
  approval:
    decision: approve
    note: Ready to ship.
```

Relevant fields:

- `description`: required task text
- `flow`: optional flow selector or YAML path
- `profile`: optional execution profile selector or YAML path
- `policy`: optional project policy selector or YAML path
- `sandbox`: required for real runs unless supplied by profile/task merge
- `capabilities`: optional task-scoped capability references
- `inputs`: free-form structured data available to flow states
- `approvals`: seeded approval outcomes keyed by approval state id

Example seeded approvals:

- `software_patch` uses the approval state id `approve`
- `incident_triage` uses the approval state id `approval`

Merge rules:

- positional task description overrides the description from `--task-file`
- `--workflow`, `--profile`, and `--policy` override task-file values
- `--sandbox` overrides the sandbox from `--task-file`
- if one or more `--capability` flags are provided, they replace the capability list from `--task-file`

Runnable examples live in [../examples/configurable-flows](../examples/configurable-flows).

## Secondary Interfaces

### `tui`

Run the Bubble Tea interface against a live workflow or demo stream.

```bash
coop tui --demo
coop tui --task-file examples/configurable-flows/software_patch.task.yaml
coop tui --sandbox workspace-write "implement a health check endpoint"
```

Live TUI runs use the same flow/profile/policy contract as `run`.

Behavior:

- with an interactive TTY, `coop tui` launches the full Bubble Tea interface
- without a controlling TTY, `coop tui` automatically falls back to plain workflow output
- fallback execution still runs the task and prints progress, final summary, and artifact paths instead of crashing

The fallback path is especially useful for CI-like shells, remote logs, or quick non-interactive smoke checks.

### `gui`

Run the Gio-based exploratory GUI.

```bash
go build -tags gio -o coop ./cmd/coop
coop gui --demo "review the workflow"
coop gui --task-file examples/configurable-flows/software_patch.task.yaml
```

The GUI is not the primary supported runtime path. Treat it as a secondary interface and demo surface. Default builds use a stub and require `-tags gio` plus Gio system libraries for the real GUI. Live GUI runs use the same task contract as `run`.

## Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `CODEX_CLI_PATH` | `codex` | Override Codex CLI binary path |
| `COOPERATIONS_DIR` | `.cooperations` | Task and handoff storage directory |
| `COOPERATIONS_GENERATED_DIR` | `generated` | Generated artifact output directory |
| `LOG_LEVEL` | `info` | Runtime logging level |
| `MAX_REVIEW_CYCLES` | `2` | Maximum review loop count |

## Local Output Layout

Task state is stored locally:

```text
.cooperations/
  tasks.json
  handoffs/
generated/
  <task-id>/
    code/
    design.md
    review.md
    README.md
```

Each task record includes description, flow/profile/policy selection, sandbox, and capability references.

## Notes On Scope

- `flows list`, `flows show`, `flows validate`, `flows generate-task`, `status`, `history`, and `run --dry-run` work without Codex CLI initialization.
- Real workflow execution requires `codex` to be installed and authenticated.
- `recon_assessment` is supported as config and validation surface, but default CLI execution still requires a wired MCP backend.
- Research documents in `docs/` are reference material, not part of the default runtime contract.
