package orchestrator

import (
	"fmt"
	"strings"

	"cooperations/internal/adapters"
	"cooperations/internal/types"
)

// AppConfig describes the runtime wiring for the local orchestrator.
// It keeps advanced role/profile configuration, but only for the
// implemented CLI-based runtime.
type AppConfig struct {
	Roles    map[string]string       `yaml:"roles"`
	Models   map[string]ModelProfile `yaml:"models"`
	Workflow WorkflowConfig          `yaml:"workflow"`
}

// ModelProfile describes one runnable CLI-backed model profile.
type ModelProfile struct {
	Provider string                   `yaml:"provider"`
	Claude   adapters.ClaudeCLIConfig `yaml:"claude"`
	Codex    adapters.CodexCLIConfig  `yaml:"codex"`
}

// DefaultAppConfig returns the supported runtime defaults.
func DefaultAppConfig() AppConfig {
	return AppConfig{
		Roles: map[string]string{
			string(types.RoleArchitect):   "architect_default",
			string(types.RoleImplementer): "implementer_default",
			string(types.RoleReviewer):    "reviewer_default",
			string(types.RoleNavigator):   "navigator_default",
		},
		Models: map[string]ModelProfile{
			"architect_default": {
				Provider: string(types.ModelCodexCLI),
				Codex: adapters.CodexCLIConfig{
					Model:                "gpt-5.4",
					ModelReasoningEffort: "high",
				},
			},
			"implementer_default": {
				Provider: string(types.ModelCodexCLI),
				Codex: adapters.CodexCLIConfig{
					Model:                "gpt-5.3-codex",
					ModelReasoningEffort: "medium",
				},
			},
			"reviewer_default": {
				Provider: string(types.ModelCodexCLI),
				Codex: adapters.CodexCLIConfig{
					Model:                "gpt-5.4",
					ModelReasoningEffort: "high",
				},
			},
			"navigator_default": {
				Provider: string(types.ModelCodexCLI),
				Codex: adapters.CodexCLIConfig{
					Model:                "gpt-5.4-mini",
					ModelReasoningEffort: "low",
				},
			},
		},
		Workflow: WorkflowConfig{
			MaxReviewCycles: 2,
			RoleTaskTypes: map[string]string{
				string(types.RoleArchitect):   "design",
				string(types.RoleImplementer): "implementation",
				string(types.RoleReviewer):    "review",
				string(types.RoleNavigator):   "navigation",
			},
		},
	}
}

// ApplyAppDefaults merges caller-provided config with supported defaults.
func ApplyAppDefaults(cfg AppConfig) AppConfig {
	defaults := DefaultAppConfig()

	out := AppConfig{
		Roles:    mergeStringMaps(defaults.Roles, cfg.Roles),
		Models:   mergeModelProfiles(defaults.Models, cfg.Models),
		Workflow: defaults.Workflow,
	}

	if cfg.Workflow.MaxReviewCycles > 0 {
		out.Workflow.MaxReviewCycles = cfg.Workflow.MaxReviewCycles
	}
	out.Workflow.RoleTaskTypes = mergeStringMaps(defaults.Workflow.RoleTaskTypes, cfg.Workflow.RoleTaskTypes)

	return out
}

func mergeStringMaps(base map[string]string, override map[string]string) map[string]string {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}

	out := make(map[string]string, len(base)+len(override))
	for key, value := range base {
		out[key] = value
	}
	for key, value := range override {
		if strings.TrimSpace(value) == "" {
			continue
		}
		out[key] = value
	}

	return out
}

func mergeModelProfiles(base map[string]ModelProfile, override map[string]ModelProfile) map[string]ModelProfile {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}

	out := make(map[string]ModelProfile, len(base)+len(override))
	for key, value := range base {
		out[key] = value
	}
	for key, value := range override {
		current, ok := out[key]
		if !ok {
			out[key] = value
			continue
		}
		out[key] = mergeModelProfile(current, value)
	}

	return out
}

func mergeModelProfile(base ModelProfile, override ModelProfile) ModelProfile {
	out := base

	if provider := normalizeProvider(override.Provider); provider != "" {
		out.Provider = provider
	}

	if override.Claude.BinaryPath != "" {
		out.Claude.BinaryPath = override.Claude.BinaryPath
	}
	if override.Claude.Timeout > 0 {
		out.Claude.Timeout = override.Claude.Timeout
	}
	if override.Claude.Model != "" {
		out.Claude.Model = override.Claude.Model
	}

	if override.Codex.BinaryPath != "" {
		out.Codex.BinaryPath = override.Codex.BinaryPath
	}
	if override.Codex.Timeout > 0 {
		out.Codex.Timeout = override.Codex.Timeout
	}
	if override.Codex.Model != "" {
		out.Codex.Model = override.Codex.Model
	}
	if override.Codex.ModelReasoningEffort != "" {
		out.Codex.ModelReasoningEffort = override.Codex.ModelReasoningEffort
	}
	if override.Codex.WorkDir != "" {
		out.Codex.WorkDir = override.Codex.WorkDir
	}

	return out
}

func normalizeRoleProfiles(input map[string]string) (map[types.Role]string, error) {
	out := make(map[types.Role]string, len(input))
	for rawRole, profileName := range input {
		role, err := parseRole(rawRole)
		if err != nil {
			return nil, err
		}
		if role == types.RoleHuman {
			continue
		}
		name := strings.TrimSpace(profileName)
		if name == "" {
			return nil, fmt.Errorf("empty profile for role %q", rawRole)
		}
		out[role] = name
	}
	return out, nil
}

func normalizeRoleTaskTypes(input map[string]string) (map[types.Role]string, error) {
	out := make(map[types.Role]string, len(input))
	for rawRole, taskType := range input {
		role, err := parseRole(rawRole)
		if err != nil {
			return nil, err
		}
		if role == types.RoleHuman {
			continue
		}
		value := strings.TrimSpace(taskType)
		if value == "" {
			value = strings.TrimSpace(rawRole)
		}
		out[role] = value
	}
	return out, nil
}

func parseRole(raw string) (types.Role, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(types.RoleArchitect):
		return types.RoleArchitect, nil
	case string(types.RoleImplementer):
		return types.RoleImplementer, nil
	case string(types.RoleReviewer):
		return types.RoleReviewer, nil
	case string(types.RoleNavigator):
		return types.RoleNavigator, nil
	case string(types.RoleHuman):
		return types.RoleHuman, nil
	case string(types.RoleSystem):
		return types.RoleSystem, nil
	default:
		return "", fmt.Errorf("unsupported role %q", raw)
	}
}

func normalizeProvider(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}
