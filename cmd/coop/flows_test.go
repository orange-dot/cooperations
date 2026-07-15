package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cooperations/internal/types"
	yaml "go.yaml.in/yaml/v3"
)

func TestFlowsList_ShowsBuiltins(t *testing.T) {
	output, err := executeRootCommand(t, "flows", "list")
	if err != nil {
		t.Fatalf("executeRootCommand() error = %v\n%s", err, output)
	}
	for _, want := range []string{
		"Flows",
		"software_patch",
		"recon_assessment",
		"incident_triage",
		"Execution Profiles",
		"Project Policies",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q\n%s", want, output)
		}
	}
}

func TestFlowsShow_JSON(t *testing.T) {
	output, err := executeRootCommand(t, "flows", "show", "software_patch", "--json")
	if err != nil {
		t.Fatalf("executeRootCommand() error = %v\n%s", err, output)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(output), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v\n%s", err, output)
	}

	flow, ok := payload["flow"].(map[string]any)
	if !ok {
		t.Fatalf("missing flow payload: %#v", payload)
	}
	if flow["id"] != "software_patch" {
		t.Fatalf("flow.id = %#v, want software_patch", flow["id"])
	}
	if payload["default_profile"] != "default_workspace_write" {
		t.Fatalf("default_profile = %#v, want default_workspace_write", payload["default_profile"])
	}
}

func TestFlowsValidate_PassesForSoftwarePatch(t *testing.T) {
	t.Setenv("CODEX_CLI_PATH", "/bin/echo")

	output, err := executeRootCommand(t, "flows", "validate", "--workflow", "software_patch", "--profile", "default_workspace_write", "--policy", "default_local", "Implement the endpoint")
	if err != nil {
		t.Fatalf("executeRootCommand() error = %v\n%s", err, output)
	}
	if !strings.Contains(output, "Validation: PASS") {
		t.Fatalf("expected PASS output\n%s", output)
	}
}

func TestFlowsValidate_FailsForMCPFlow(t *testing.T) {
	t.Setenv("CODEX_CLI_PATH", "/bin/echo")

	output, err := executeRootCommand(t, "flows", "validate", "--workflow", "recon_assessment", "--profile", "recon_conservative", "--policy", "default_local", "Assess the targets")
	if err == nil {
		t.Fatalf("expected validation failure\n%s", output)
	}
	if !strings.Contains(output, "mcp") {
		t.Fatalf("expected MCP failure details\n%s", output)
	}
}

func TestFlowsGenerateTask_EmitsYAML(t *testing.T) {
	output, err := executeRootCommand(t, "flows", "generate-task", "--workflow", "incident_triage", "--seed-approval", "approve")
	if err != nil {
		t.Fatalf("executeRootCommand() error = %v\n%s", err, output)
	}

	var req types.TaskRequest
	if err := yaml.Unmarshal([]byte(output), &req); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v\n%s", err, output)
	}

	if req.Flow != "incident_triage" {
		t.Fatalf("flow = %q, want incident_triage", req.Flow)
	}
	if req.Profile != "incident_conservative" {
		t.Fatalf("profile = %q, want incident_conservative", req.Profile)
	}
	if _, ok := req.Approvals["approval"]; !ok {
		t.Fatalf("expected seeded approval in task template: %#v", req.Approvals)
	}
}

func executeRootCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()

	cmd := newRootCmd()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)

	err := cmd.Execute()
	combined := strings.TrimSpace(stdout.String())
	if errText := strings.TrimSpace(stderr.String()); errText != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += errText
	}
	return combined, err
}

func TestExampleTaskFiles_ParseAndLocalOverrideValidates(t *testing.T) {
	exampleDir := filepath.Clean(filepath.Join("..", "..", "examples", "configurable-flows"))
	paths := []string{
		filepath.Join(exampleDir, "software_patch.task.yaml"),
		filepath.Join(exampleDir, "software_patch.seeded-approval.task.yaml"),
		filepath.Join(exampleDir, "recon_assessment.task.yaml"),
		filepath.Join(exampleDir, "incident_triage.task.yaml"),
		filepath.Join(exampleDir, "incident_triage.seeded-approval.task.yaml"),
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("example %s missing: %v", path, err)
		}
		var req types.TaskRequest
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read example %s: %v", path, err)
		}
		if err := yaml.Unmarshal(data, &req); err != nil {
			t.Fatalf("parse example %s: %v", path, err)
		}
	}

	overrideRoot := filepath.Join(exampleDir, "local-overrides")
	repoRoot := t.TempDir()
	copyDir(t, filepath.Join(overrideRoot, "cooperations"), filepath.Join(repoRoot, "cooperations"))
	copyFile(t, filepath.Join(overrideRoot, "task.yaml"), filepath.Join(repoRoot, "task.yaml"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.Chdir(repoRoot); err != nil {
		t.Fatalf("Chdir() error = %v", err)
	}

	t.Setenv("CODEX_CLI_PATH", "/bin/echo")
	output, err := executeRootCommand(t, "flows", "validate", "--task-file", "task.yaml")
	if err != nil {
		t.Fatalf("override validate error = %v\n%s", err, output)
	}
	if !strings.Contains(output, "workspace_lite") {
		t.Fatalf("expected local profile in validation output\n%s", output)
	}
}

func copyDir(t *testing.T, src string, dst string) {
	t.Helper()

	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("ReadDir(%s) error = %v", src, err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", dst, err)
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			copyDir(t, srcPath, dstPath)
			continue
		}
		copyFile(t, srcPath, dstPath)
	}
}

func copyFile(t *testing.T, src string, dst string) {
	t.Helper()

	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, data, 0644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", dst, err)
	}
}
