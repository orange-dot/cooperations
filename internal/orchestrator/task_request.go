package orchestrator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cooperations/internal/capabilities"
	"cooperations/internal/types"
	yaml "go.yaml.in/yaml/v3"
)

// LoadTaskRequestFile parses a structured task request from JSON or YAML.
func LoadTaskRequestFile(path string) (types.TaskRequest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return types.TaskRequest{}, fmt.Errorf("read task file: %w", err)
	}

	var req types.TaskRequest
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		if err := json.Unmarshal(data, &req); err != nil {
			return types.TaskRequest{}, fmt.Errorf("parse JSON task file: %w", err)
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &req); err != nil {
			return types.TaskRequest{}, fmt.Errorf("parse YAML task file: %w", err)
		}
	default:
		return types.TaskRequest{}, fmt.Errorf("unsupported task file type %q", filepath.Ext(path))
	}

	return NormalizeTaskRequest(req)
}

// NormalizeTaskRequest trims and canonicalizes task-level execution settings.
func NormalizeTaskRequest(req types.TaskRequest) (types.TaskRequest, error) {
	req.Description = strings.TrimSpace(req.Description)
	req.Flow = strings.TrimSpace(req.Flow)
	req.Profile = strings.TrimSpace(req.Profile)
	req.Policy = strings.TrimSpace(req.Policy)

	if req.Sandbox != "" {
		sandbox, err := NormalizeSandboxMode(string(req.Sandbox))
		if err != nil {
			return types.TaskRequest{}, err
		}
		req.Sandbox = sandbox
	}

	caps, err := capabilities.NormalizeReferences(req.Capabilities)
	if err != nil {
		return types.TaskRequest{}, err
	}
	req.Capabilities = caps

	if len(req.Approvals) > 0 {
		normalized := make(map[string]types.ApprovalDecision, len(req.Approvals))
		for key, approval := range req.Approvals {
			trimmedKey := strings.TrimSpace(key)
			if trimmedKey == "" {
				continue
			}
			normalized[trimmedKey] = types.ApprovalDecision{
				Decision: strings.ToLower(strings.TrimSpace(approval.Decision)),
				Note:     strings.TrimSpace(approval.Note),
				ReturnTo: strings.TrimSpace(approval.ReturnTo),
			}
		}
		req.Approvals = normalized
	}

	return req, nil
}

// NormalizeSandboxMode validates and canonicalizes a sandbox mode.
func NormalizeSandboxMode(raw string) (types.SandboxMode, error) {
	switch value := types.SandboxMode(strings.TrimSpace(strings.ToLower(raw))); value {
	case "":
		return "", nil
	case types.SandboxReadOnly, types.SandboxWorkspaceWrite, types.SandboxDangerFullAccess:
		return value, nil
	default:
		return "", fmt.Errorf("sandbox must be one of: read-only, workspace-write, danger-full-access")
	}
}

// ValidateRunnableTaskRequest enforces the fail-closed execution contract.
func ValidateRunnableTaskRequest(req types.TaskRequest) error {
	if strings.TrimSpace(req.Description) == "" {
		return fmt.Errorf("task description is required")
	}
	if req.Sandbox == "" {
		return fmt.Errorf("sandbox is required for real task execution")
	}
	if _, err := capabilities.ResolvePromptSection(req.Capabilities); err != nil {
		return err
	}
	return nil
}
