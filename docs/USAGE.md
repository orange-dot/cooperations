# Cooperations Usage

See [STATUS.md](STATUS.md) for the current implementation matrix. This document focuses on the supported runtime paths.

## Prerequisites

- Go 1.24+
- Installed `claude` CLI
- Installed `codex` CLI

The repository does not manage provider API keys directly. Authenticate each CLI with its own setup flow before running real tasks.

## Build

```bash
cp .env.example .env
go build -o coop ./cmd/coop
```

## Core Commands

### `run`

Execute a task through the orchestrated workflow.

```bash
coop run <task> [flags]
```

Flags:

- `--output`, `-o`: write generated code to a file
- `--dry-run`: show routing decision without running model tooling
- `--verbose`, `-v`: show detailed output
- `--max-cycles`: override review cycle limit
- `--workflow`: reserved workflow hint for future use

Examples:

```bash
coop run --dry-run "implement a health check endpoint"
coop run "implement a health check endpoint"
coop run -o internal/example/generated.go "implement a parser"
```

### `status`

Show the most recent task or a specific task.

```bash
coop status
coop status <task_id>
```

### `history`

List recent task history.

```bash
coop history
coop history --limit=20
```

## Secondary Interfaces

### `tui`

Run the Bubble Tea interface against a live workflow or demo stream.

```bash
coop tui "implement a health check endpoint"
coop tui --demo
```

### `gui`

Run the Gio-based exploratory GUI.

```bash
go build -tags gio -o coop ./cmd/coop
coop gui --demo "review the workflow"
coop gui "implement a health check endpoint"
```

The GUI is not the primary supported runtime path. Treat it as a secondary interface and demo surface. Default builds use a stub and require `-tags gio` plus Gio system libraries for the real GUI.

## Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `CLAUDE_CLI_PATH` | `claude` | Override Claude CLI binary path |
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
    summary.md
```

## Notes On Scope

- `status`, `history`, and `run --dry-run` work without model CLI initialization.
- Real workflow execution requires the configured CLI tools to be installed and authenticated.
- Research documents in `docs/` are reference material, not part of the default runtime contract.
