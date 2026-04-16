# Cooperations Status

This document is the source of truth for what Cooperations currently implements versus what remains experimental.

## Implemented Core

- Declarative configurable-flow engine with typed states including `agent`, `shell`, `mcp`, `approval`, `choice`, `wait`, `parallel`, `report`, `artifact`, `succeed`, and `fail`
- Three-layer config model:
  - flow definition
  - execution profile
  - project policy
- Built-in presets:
  - flows: `software_patch`, `recon_assessment`, `incident_triage`
  - profiles: `default_workspace_write`, `recon_conservative`, `incident_conservative`
  - project policy: `default_local`
- CLI commands:
  - `run`, `status`, `history`
  - `flows list`, `flows show`, `flows validate`, `flows generate-task`
- Dry-run preview of resolved flow/profile/policy without requiring model CLIs
- Per-task sandbox contract for real runs
- Optional task-scoped capability references for plugins and skills
- Local task, handoff, artifact, and workflow-state persistence with flow/profile/policy metadata
- Codex CLI as the default runtime adapter on Linux/bash
- Shared workflow event model used by the orchestrator and interfaces

## Supported But Partial

- `approval` states are implemented and support seeded decisions plus unattended defaults
- `mcp` is a first-class typed flow state and validates truthfully, but the default CLI runtime still requires an injected MCP executor for real execution
- Local override discovery works from `cooperations/` and `.cooperations/`, but there is not yet a full interactive config authoring workflow

## Secondary Interfaces

- `tui`: supported secondary interface for interactive workflow execution, with plain fallback output when no controlling TTY is available
- `gui`: exploratory/demo interface built on Gio and enabled explicitly with `-tags gio`

## Experimental / Reference

- RVR and confidence-scoring documents
- Meta-cognitive reasoning and long-context research notes
- Planning documents and design explorations
- Historical benchmark-style and evaluation notes

## Not Part Of The Current Runtime Contract

- Learned or adaptive routing beyond explicit flow definitions
- Hidden autonomous control flow outside the selected flow/profile/policy bundle
- Wired RVR execution in the default runtime path
- Benchmark automation or reproducible performance evaluation pipeline
- OpenAI API integration or SDK-based provider runtime
- Visual flow editor or GUI-first config authoring
- Production-readiness claims for the GUI or research layers
- Default builds that assume desktop GUI system libraries are present
