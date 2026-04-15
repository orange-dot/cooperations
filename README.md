# Cooperations

Local-first research toolkit for orchestrating specialized AI agents in software workflows.

Cooperations explores a role-based workflow built around explicit handoffs between `architect`, `implementer`, `reviewer`, and `navigator` agents. The current project favors inspectable local execution over opaque automation: tasks, handoffs, generated artifacts, and workflow history are stored on disk, and the runtime is intentionally split between implemented behavior and experimental research directions.

## Status

See [docs/STATUS.md](docs/STATUS.md) for the source-of-truth status matrix. In short:

- Implemented core: CLI orchestration, heuristic routing, local task/handoff storage, Claude CLI and Codex CLI adapters
- Secondary interfaces: Bubble Tea TUI and an opt-in Gio GUI build
- Experimental/reference: RVR, meta-cognitive reasoning notes, benchmark and planning documents

## Quick Start

Requirements:

- Go 1.24+
- Installed `claude` CLI for Claude-backed roles
- Installed `codex` CLI for Codex-backed roles
- Optional local overrides from `.env.example`

Authentication for model providers is handled by the respective CLI tools, not by this repository.

Build:

```bash
cp .env.example .env
go build -o coop ./cmd/coop
```

Inspect routing without running any model tooling:

```bash
./coop run --dry-run "implement a health check endpoint"
./coop history
```

Run the CLI workflow:

```bash
./coop run "implement a health check endpoint"
./coop status
```

Optional interfaces:

```bash
./coop tui "implement a health check endpoint"
go build -tags gio -o coop ./cmd/coop
./coop gui --demo "review the workflow"
```

## What Works Now

- Keyword/heuristic routing into specialized roles
- Local task persistence under `.cooperations/`
- Generated artifacts and task summaries under `generated/`
- CLI-backed role execution using Claude Code and Codex
- Shared workflow event model used by the orchestrator, TUI, and GUI

## Stability Tiers

### Implemented Core

- `coop run`, `coop status`, `coop history`
- Role/profile runtime wiring
- Local handoff and artifact persistence
- TUI stream/event model

### Secondary Interfaces

- `coop tui` for interactive workflow execution
- `coop gui` as an exploratory interface for demo and playback flows when built with `-tags gio`

### Experimental / Reference

- RVR and confidence-scoring documents in `docs/`
- Long-form planning and design documents
- Historical evaluation notes in `docs/WORK_JOURNAL.md`

## Project Layout

- `cmd/coop/`: CLI entrypoint
- `internal/orchestrator/`: workflow engine, config, hooks, and routing
- `internal/agents/`: role-specific agent wrappers
- `internal/adapters/`: CLI adapters for Claude Code and Codex
- `internal/context/`: local task, handoff, and artifact storage
- `internal/tui/`: Bubble Tea interface and shared workflow stream types
- `internal/gui/`: Gio-based exploratory interface
- `docs/`: status, usage, plans, and research/reference material

## Documentation

- [docs/STATUS.md](docs/STATUS.md): current implemented vs experimental behavior
- [docs/USAGE.md](docs/USAGE.md): command usage and runtime expectations
- [docs/STRATEGY.md](docs/STRATEGY.md): research/strategy direction
- [docs/WORK_JOURNAL.md](docs/WORK_JOURNAL.md): historical evaluation notes

## Security

See [SECURITY.md](SECURITY.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

GNU Affero General Public License v3.0. See [LICENSE](LICENSE).
