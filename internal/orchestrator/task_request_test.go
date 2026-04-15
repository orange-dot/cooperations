package orchestrator

import (
	"os"
	"path/filepath"
	"testing"

	"cooperations/internal/types"
)

func TestNormalizeTaskRequest_NormalizesSandboxAndCapabilities(t *testing.T) {
	req, err := NormalizeTaskRequest(types.TaskRequest{
		Description:  "Implement the feature",
		Sandbox:      "WORKSPACE-WRITE",
		Capabilities: []string{" skill:playwright ", "plugin:authorial-player-models", "skill:playwright"},
	})
	if err != nil {
		t.Fatalf("NormalizeTaskRequest() error = %v", err)
	}

	if req.Sandbox != types.SandboxWorkspaceWrite {
		t.Fatalf("sandbox = %q, want %q", req.Sandbox, types.SandboxWorkspaceWrite)
	}
	if len(req.Capabilities) != 2 {
		t.Fatalf("capabilities len = %d, want 2", len(req.Capabilities))
	}
}

func TestLoadTaskRequestFile_JSONAndYAML(t *testing.T) {
	dir := t.TempDir()

	jsonPath := filepath.Join(dir, "task.json")
	if err := os.WriteFile(jsonPath, []byte(`{"description":"Implement JSON task","sandbox":"read-only","capabilities":["skill:playwright"]}`), 0644); err != nil {
		t.Fatalf("write JSON task: %v", err)
	}
	yamlPath := filepath.Join(dir, "task.yaml")
	yamlContent := "description: Implement YAML task\nsandbox: workspace-write\ncapabilities:\n  - plugin:authorial-player-models\n"
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write YAML task: %v", err)
	}

	jsonReq, err := LoadTaskRequestFile(jsonPath)
	if err != nil {
		t.Fatalf("LoadTaskRequestFile(JSON) error = %v", err)
	}
	if jsonReq.Sandbox != types.SandboxReadOnly {
		t.Fatalf("json sandbox = %q, want %q", jsonReq.Sandbox, types.SandboxReadOnly)
	}

	yamlReq, err := LoadTaskRequestFile(yamlPath)
	if err != nil {
		t.Fatalf("LoadTaskRequestFile(YAML) error = %v", err)
	}
	if yamlReq.Sandbox != types.SandboxWorkspaceWrite {
		t.Fatalf("yaml sandbox = %q, want %q", yamlReq.Sandbox, types.SandboxWorkspaceWrite)
	}
}

func TestValidateRunnableTaskRequest_RequiresSandbox(t *testing.T) {
	err := ValidateRunnableTaskRequest(types.TaskRequest{
		Description: "Implement the feature",
	})
	if err == nil {
		t.Fatal("expected sandbox validation error")
	}
}
