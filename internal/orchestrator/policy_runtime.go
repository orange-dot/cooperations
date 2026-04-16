package orchestrator

import (
	"fmt"
	"strings"

	"cooperations/internal/types"
)

func buildAgentRuntime(base AppConfig, policy ProjectPolicyDocument) (agentRuntimeConfig, error) {
	cfg := ApplyAppDefaults(base)
	roleProfiles, err := normalizeRoleProfiles(cfg.Roles)
	if err != nil {
		return agentRuntimeConfig{}, err
	}
	modelProfiles := mergeModelProfiles(nil, cfg.Models)

	for rawRole, rolePolicy := range policy.Roles {
		role, err := parseRole(rawRole)
		if err != nil {
			return agentRuntimeConfig{}, err
		}
		if role == types.RoleHuman || role == types.RoleSystem || rolePolicy.ManualOnly {
			continue
		}

		assignment, ok := resolveRoleAssignment(policy.Policy, rolePolicy)
		if !ok {
			continue
		}

		profileName := fmt.Sprintf("policy_%s", role)
		profile, err := synthesizeModelProfile(cfg, role, assignment)
		if err != nil {
			return agentRuntimeConfig{}, err
		}
		modelProfiles[profileName] = profile
		roleProfiles[role] = profileName
	}

	return agentRuntimeConfig{
		roleProfiles:  roleProfiles,
		modelProfiles: modelProfiles,
	}, nil
}

func resolveRoleAssignment(rules ProjectRules, policy RolePolicy) (ModelAssignment, bool) {
	if policy.DefaultAssignment.Provider != "" {
		return policy.DefaultAssignment, true
	}
	if len(policy.FallbackAssignments) > 0 {
		return policy.FallbackAssignments[0], true
	}
	if rules.RequireExplicitChoiceWhenDefaultMissing {
		return ModelAssignment{}, false
	}
	return ModelAssignment{}, false
}

func synthesizeModelProfile(cfg AppConfig, role types.Role, assignment ModelAssignment) (ModelProfile, error) {
	provider := normalizeAssignmentProvider(assignment.Provider)
	if provider == "" {
		return ModelProfile{}, fmt.Errorf("unsupported provider %q", assignment.Provider)
	}

	roleProfileName := cfg.Roles[string(role)]
	baseProfile, ok := cfg.Models[roleProfileName]
	if !ok {
		baseProfile = ModelProfile{}
	}
	out := mergeModelProfile(ModelProfile{}, baseProfile)
	out.Provider = provider

	switch provider {
	case string(types.ModelCodexCLI):
		if strings.TrimSpace(assignment.Model) != "" {
			out.Codex.Model = strings.TrimSpace(assignment.Model)
		}
		if strings.TrimSpace(assignment.ReasoningEffort) != "" {
			out.Codex.ModelReasoningEffort = strings.TrimSpace(assignment.ReasoningEffort)
		}
	case string(types.ModelClaudeCLI):
		if strings.TrimSpace(assignment.Model) != "" {
			out.Claude.Model = strings.TrimSpace(assignment.Model)
		}
	default:
		return ModelProfile{}, fmt.Errorf("unsupported provider %q", assignment.Provider)
	}

	return out, nil
}
