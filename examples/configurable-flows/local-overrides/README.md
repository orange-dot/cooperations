# Local Override Cookbook

This directory shows one minimal local override layout for `cooperations`.

Copy the `cooperations/` folder into the root of a repository where you want
to test local overrides, then validate or run the bundled task file:

```bash
cp -R examples/configurable-flows/local-overrides/cooperations /path/to/repo/
cp examples/configurable-flows/local-overrides/task.yaml /path/to/repo/
cd /path/to/repo
coop flows validate --task-file task.yaml
```

What this example demonstrates:

- `cooperations/flows/software_patch.yaml` overrides the built-in `software_patch`
  flow while keeping the same selector
- `cooperations/profiles/workspace_lite.yaml` adds a custom local execution
  profile
- `cooperations/project-policy.yaml` overrides the default local project policy

The task file intentionally selects the built-in flow id plus the custom local
profile so you can see both override styles in one run.
