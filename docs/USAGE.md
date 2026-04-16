# Cooperations Usage

See [STATUS.md](STATUS.md) for the current implementation matrix. This document focuses on the supported runtime paths.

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

## Core Commands

### `run`

Execute a task through the orchestrated workflow.

```bash
coop run [task] [flags]
```

Flags:

- `--output`, `-o`: write generated code to a file
- `--dry-run`: show routing decision without running model tooling
- `--verbose`, `-v`: show detailed output
- `--max-cycles`: override review cycle limit
- `--task-file`: load a structured task request from JSON or YAML
- `--sandbox`: required for real workflow execution
- `--capability`: repeatable task-scoped capability reference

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
coop run --dry-run "implement a health check endpoint"
coop run --sandbox workspace-write "implement a health check endpoint"
coop run --sandbox read-only "review this parser for bugs"
coop run --task-file examples/feature-request.json
coop run --task-file examples/feature-request.yaml --capability skill:playwright
coop run --sandbox workspace-write --capability plugin:authorial-player-models "update the arrangement docs"
```

Real runs fail closed if:

- no sandbox is provided
- a capability reference is malformed
- a capability is requested but not available locally

### `status`

Show the most recent task or a specific task.

```bash
coop status
coop status <task_id>
```

`status` shows task description, sandbox, and any recorded capabilities. Handoff details include model, effort, sandbox, and token usage.

### `history`

List recent task history.

```bash
coop history
coop history --limit=20
```

`history` includes sandbox and capability references when present.

## Structured Task Files

JSON and YAML task files are supported. A minimal task file looks like:

```json
{
  "description": "Add a user authentication endpoint with JWT tokens",
  "sandbox": "workspace-write",
  "capabilities": [
    "skill:playwright"
  ]
}
```

Equivalent YAML:

```yaml
description: Add a user authentication endpoint with JWT tokens
sandbox: workspace-write
capabilities:
  - skill:playwright
```

Merge rules:

- positional task description overrides the description from `--task-file`
- `--sandbox` overrides the sandbox from `--task-file`
- if one or more `--capability` flags are provided, they replace the capability list from `--task-file`

## Secondary Interfaces

### `tui`

Run the Bubble Tea interface against a live workflow or demo stream.

```bash
coop tui --demo
coop tui --sandbox workspace-write "implement a health check endpoint"
coop tui --task-file examples/feature-request.json
```

Live TUI runs use the same sandbox and capability contract as `run`.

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
coop gui --sandbox workspace-write "implement a health check endpoint"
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

Each task record includes description, status, sandbox, and capability references.

## Notes On Scope

- `status`, `history`, and `run --dry-run` work without Codex CLI initialization.
- Real workflow execution requires `codex` to be installed and authenticated.
- Research documents in `docs/` are reference material, not part of the default runtime contract.
