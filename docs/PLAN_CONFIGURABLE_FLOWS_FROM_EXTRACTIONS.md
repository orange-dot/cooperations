# Configurable Flows Extraction Plan

> Status note: This is a forward-looking design note for later implementation.
> It does not change the current runtime contract. See [STATUS.md](STATUS.md)
> for the implemented behavior today.

This document narrows the configurable-flow direction for `cooperations` to
three external source ideas only:

- `durable-functions`
- `recon-ops`
- `mamut-orch-codex`

`cooperations` itself and `superplane` are explicitly out of scope here as
source systems, except that the current hard-coded AI mob flow in
`cooperations` can later be represented as the first built-in configurable
flow.

## Goal

Turn `cooperations` into a local-first configurable flow runner for
human-led AI and shell workflows without introducing a new domain-specific
runtime for every use case.

The intended rule is:

- new flow = new data/config
- new step type = code change

That boundary keeps the runtime small and honest.

## Source Extractions

### 1. `durable-functions`: flow semantics

Extract only the abstract workflow language ideas:

- named states
- `startAt`
- `task`
- `wait`
- `choice`
- `parallel`
- `compensation`
- `succeed`
- `fail`
- retry policy
- catch/error transitions
- state-local `next`
- result placement into workflow state

Do not extract:

- Azure Functions hosting
- Durable Entities
- Service Bus ingress
- HTTP trigger model
- cloud storage assumptions

What this source contributes:

- a declarative flow definition language
- a clean separation between definition and execution
- a durable mental model for branching and recovery

### 2. `recon-ops`: execution profiles and runtime discipline

Extract these ideas:

- builtin and user-defined profiles
- validated YAML config with defaults
- start/cancel/retry lifecycle
- progress event model
- shared runtime behind CLI, UI, and MCP surfaces
- conservative validation before execution
- separation between definition, validation, execution, and persistence

Do not extract:

- recon domain logic
- findings schema as a generic workflow concept
- security-specific engine naming

What this source contributes:

- execution profiles
- validation-first runtime discipline
- a reusable pattern for one runtime exposed through multiple surfaces

### 3. `mamut-orch-codex`: project policy and role/model governance

Extract these ideas:

- project-local config
- role catalog
- model roster
- allowed/default/fallback assignments
- policy section
- timeline/event log as source of truth
- explicit human decisions
- shell as a first-class execution surface
- privileged execution as explicit policy, never hidden behavior

Do not extract:

- GTK-specific UI architecture
- desktop-only UX assumptions
- provider panel layout decisions
- embedded terminal as a required product shape

What this source contributes:

- project policy
- role/model governance
- human-led execution constraints

## Proposed Three-Layer Model

The extracted ideas should become three distinct configuration layers.

### Layer 1: Flow Definition

Purpose:

- describes the logical sequence of work
- answers: "what happens next?"

Owns:

- state graph
- step types
- transitions
- branch logic
- retry/catch/compensation semantics

Example concerns:

- review loops
- approval gates
- shell branch after AI planning
- parallel research + implementation

### Layer 2: Execution Profile

Purpose:

- describes how the flow executes operationally
- answers: "with what runtime settings does this flow run?"

Owns:

- default sandbox
- allowed capabilities
- concurrency limits
- retry ceilings
- timeout defaults
- MCP availability
- progress verbosity
- artifact retention choices

Example concerns:

- read-only review profile
- workspace-write implementation profile
- conservative MCP-enabled incident profile

### Layer 3: Project Policy

Purpose:

- describes who is allowed to do what in one project context
- answers: "which roles, models, and privileged actions are allowed here?"

Owns:

- role catalog
- provider/model assignments
- fallback assignments
- manual-only roles
- privileged shell policy
- explicit-choice requirements

Example concerns:

- reviewer must use high-reasoning model
- implementer may use Codex only
- privileged shell must always require human approval

## Minimal Config Shape

This is not a frozen schema. It is the intended decomposition.

### `flow.yaml`

```yaml
version: 1
flow:
  id: software_patch
  name: Software Patch
  start_at: plan
  states:
    plan:
      type: agent
      role: architect
      next: implement

    implement:
      type: agent
      role: implementer
      next: review

    review:
      type: agent
      role: reviewer
      on:
        approved: done
        changes_requested: implement

    done:
      type: succeed
```

### `profile.yaml`

```yaml
version: 1
profile:
  id: default_workspace_write
  sandbox: workspace-write
  capabilities: []
  defaults:
    max_review_cycles: 2
    timeout: 20m
  policy:
    allow_parallel: false
    allow_mcp_steps: true
```

### `project-policy.yaml`

```yaml
version: 1
project:
  root: /path/to/repo
roles:
  architect:
    default_assignment:
      provider: codex
      model: gpt-5.4
    allowed_assignments:
      - provider: codex
        model: gpt-5.4
  implementer:
    default_assignment:
      provider: codex
      model: gpt-5.3-codex
  reviewer:
    default_assignment:
      provider: codex
      model: gpt-5.4
policy:
  allow_privileged_shell: false
  require_explicit_choice_when_default_missing: true
```

## First Three Built-In Flow Presets

These are the first three presets worth shaping because they map cleanly onto
the extracted sources and keep the product coherent.

### 1. `software_patch`

Primary source:

- `mamut-orch-codex` for role/model policy
- `durable-functions` for explicit state transitions

Intent:

- human-led code change flow
- replacement for the current hard-coded AI mob path

Likely states:

- `plan`
- `implement`
- `review`
- `approve`
- `report`
- `done`

Why first:

- it is closest to current `cooperations`
- easiest migration path
- validates the three-layer model without new domain complexity

### 2. `recon_assessment`

Primary source:

- `recon-ops`

Intent:

- run profile-driven recon or scan workflows under explicit operator control

Likely states:

- `select_profile`
- `validate_targets`
- `start_scan`
- `wait_progress`
- `review_findings`
- `retry_or_close`
- `report`

Why second:

- strongest proof that `cooperations` can orchestrate non-coding workflows
- naturally exercises MCP steps, retries, and operator checkpoints

### 3. `incident_triage`

Primary source:

- `durable-functions` semantics
- `recon-ops` execution discipline

Intent:

- human-led triage flow with optional parallel evidence collection

Likely states:

- `classify`
- `collect_context_parallel`
- `summarize`
- `approval`
- `dispatch_actions`
- `report`

Why third:

- good stress test for `parallel`, `choice`, and approval gates
- remains local-first and operator-visible

## Boundary Failures To Avoid

These are the main places where the design will rot if the boundaries are not
kept strict.

### Failure 1: mixing flow definition with project policy

Bad shape:

- the flow file hardcodes provider/model choices
- every project needs a forked copy of the same flow

Result:

- the same logical workflow splinters across projects
- no reusable presets

Rule:

- flow definition may refer to `role`
- project policy decides provider/model assignment for that role

### Failure 2: mixing execution profile with flow semantics

Bad shape:

- timeout, sandbox, MCP, and retention rules are embedded in every flow state

Result:

- operational tuning becomes schema sprawl
- the same flow cannot run under different risk postures

Rule:

- flow says what steps exist
- profile says how aggressively or conservatively they execute

### Failure 3: using config to hide new step behavior

Bad shape:

- YAML invents pseudo-step types that are really new code paths

Result:

- runtime becomes implicit and unreviewable
- debugging turns into archaeology

Rule:

- if behavior needs a truly new executor, add a real step type in code
- if behavior can be expressed with existing executors, keep it in config

### Failure 4: turning every domain object into a primitive

Bad shape:

- recon-specific findings, editorial manifests, or deployment payloads become
  baked-in global workflow primitives

Result:

- the core runtime becomes domain-contaminated

Rule:

- core primitives stay generic
- domain data travels as state payloads or artifacts

### Failure 5: making autonomy implicit

Bad shape:

- retries, privileged shell, or MCP actions happen without explicit visibility

Result:

- the product stops being inspectable and human-led

Rule:

- autonomy levels must be explicit in profile and policy
- risky actions remain visible timeline events

## Recommended Implementation Order

1. Represent the current hard-coded AI mob flow as `software_patch`.
2. Introduce the three-layer config model without expanding the executor set.
3. Add `recon_assessment` using existing shell/MCP-style execution surfaces.
4. Add `incident_triage` only after `choice`, `parallel`, and approval behavior
   are proven in the runtime.

## Short Decision Summary

- `durable-functions` should shape the flow language.
- `recon-ops` should shape execution profiles and runtime discipline.
- `mamut-orch-codex` should shape project policy and role/model governance.
- `cooperations` should not become a generic platform before these three
  boundaries are made explicit and small.
