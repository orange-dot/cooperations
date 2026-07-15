# Configurable Flow Examples

This directory contains runnable task-file examples for the built-in flow system.

Files:

- `software_patch.task.yaml`: minimal built-in software patch flow
- `software_patch.seeded-approval.task.yaml`: same flow with the `approve` gate pre-seeded
- `recon_assessment.task.yaml`: recon-oriented flow that demonstrates `mcp` validation
- `incident_triage.task.yaml`: incident flow with structured `inputs`
- `incident_triage.seeded-approval.task.yaml`: incident flow with the `approval` state pre-seeded
- `local-overrides/`: cookbook for overriding built-ins from `cooperations/` in another repo

Useful commands:

```bash
coop flows validate --task-file examples/configurable-flows/software_patch.task.yaml
coop flows validate --task-file examples/configurable-flows/recon_assessment.task.yaml
coop flows generate-task --workflow incident_triage --seed-approval approve
coop run --task-file examples/configurable-flows/software_patch.seeded-approval.task.yaml
```

Notes:

- The generated examples are YAML-first because `flows generate-task` currently emits YAML.
- `recon_assessment` is expected to validate truthfully around MCP readiness; default CLI execution still needs a wired MCP executor.
