package orchestrator

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"cooperations/internal/capabilities"
	"cooperations/internal/types"
	yaml "go.yaml.in/yaml/v3"
)

type resolvedConfigPath struct {
	Path   string
	Source string
}

func resolveExecutionBundle(repoRoot string, req types.TaskRequest) (executionBundle, error) {
	flowID := strings.TrimSpace(req.Flow)
	if flowID == "" {
		flowID = defaultFlowID
	}
	profileID := strings.TrimSpace(req.Profile)
	if profileID == "" {
		profileID = defaultProfileForFlow(flowID)
	}
	policyID := strings.TrimSpace(req.Policy)
	if policyID == "" {
		policyID = defaultPolicyID
	}

	flow, err := loadFlowDefinition(repoRoot, flowID)
	if err != nil {
		return executionBundle{}, err
	}
	profile, err := loadExecutionProfile(repoRoot, profileID)
	if err != nil {
		return executionBundle{}, err
	}
	policy, err := loadProjectPolicy(repoRoot, policyID)
	if err != nil {
		return executionBundle{}, err
	}

	bundle := executionBundle{
		Flow:    flow,
		Profile: profile,
		Policy:  policy,
	}
	if err := validateExecutionBundle(bundle); err != nil {
		return executionBundle{}, err
	}
	return bundle, nil
}

func applyExecutionProfile(req types.TaskRequest, profile ExecutionProfile) (types.TaskRequest, error) {
	if req.Sandbox == "" && profile.Sandbox != "" {
		req.Sandbox = profile.Sandbox
	}

	caps := append([]string(nil), profile.Capabilities...)
	caps = append(caps, req.Capabilities...)
	normalizedCaps, err := capabilities.NormalizeReferences(caps)
	if err != nil {
		return types.TaskRequest{}, err
	}
	req.Capabilities = normalizedCaps

	if strings.TrimSpace(req.Profile) == "" {
		req.Profile = profile.ID
	}
	return req, nil
}

func loadFlowDefinition(repoRoot string, id string) (FlowDefinition, error) {
	path, err := resolveConfigPath(repoRoot, id, "flows", id+".yaml", "builtins/flows")
	if err != nil {
		return FlowDefinition{}, err
	}
	var doc FlowDocument
	if err := loadYAMLDocument(path, &doc); err != nil {
		return FlowDefinition{}, err
	}
	if doc.Version == 0 {
		doc.Version = 1
	}
	if doc.Flow.ID == "" {
		doc.Flow.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return doc.Flow, nil
}

func loadExecutionProfile(repoRoot string, id string) (ExecutionProfile, error) {
	path, err := resolveConfigPath(repoRoot, id, "profiles", id+".yaml", "builtins/profiles")
	if err != nil {
		return ExecutionProfile{}, err
	}
	var doc ExecutionProfileDocument
	if err := loadYAMLDocument(path, &doc); err != nil {
		return ExecutionProfile{}, err
	}
	if doc.Version == 0 {
		doc.Version = 1
	}
	if doc.Profile.ID == "" {
		doc.Profile.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	doc.Profile.Capabilities, err = capabilities.NormalizeReferences(doc.Profile.Capabilities)
	if err != nil {
		return ExecutionProfile{}, err
	}
	if doc.Profile.Sandbox != "" {
		sandbox, err := NormalizeSandboxMode(string(doc.Profile.Sandbox))
		if err != nil {
			return ExecutionProfile{}, err
		}
		doc.Profile.Sandbox = sandbox
	}
	return doc.Profile, nil
}

func loadProjectPolicy(repoRoot string, id string) (ProjectPolicyDocument, error) {
	filename := id + ".yaml"
	if id == defaultPolicyID {
		filename = "default_local.yaml"
	}
	path, err := resolveConfigPath(repoRoot, id, "project-policies", filename, "builtins/project-policies")
	if err != nil {
		return ProjectPolicyDocument{}, err
	}
	var doc ProjectPolicyDocument
	if err := loadYAMLDocument(path, &doc); err != nil {
		return ProjectPolicyDocument{}, err
	}
	if doc.Version == 0 {
		doc.Version = 1
	}
	if doc.ID == "" {
		doc.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return doc, nil
}

func resolveConfigLocation(repoRoot string, selector string, localDir string, fallbackFile string, builtinDir string) (resolvedConfigPath, error) {
	if explicit := strings.TrimSpace(selector); explicit != "" && (strings.ContainsRune(explicit, os.PathSeparator) || strings.HasSuffix(explicit, ".yaml") || strings.HasSuffix(explicit, ".yml")) {
		if _, err := os.Stat(explicit); err == nil {
			return resolvedConfigPath{Path: explicit, Source: "local"}, nil
		}
		candidate := filepath.Join(repoRoot, explicit)
		if _, err := os.Stat(candidate); err == nil {
			return resolvedConfigPath{Path: candidate, Source: "local"}, nil
		}
		return resolvedConfigPath{}, fmt.Errorf("config file not found: %s", selector)
	}

	localCandidates := []string{
		filepath.Join(repoRoot, "cooperations", localDir, selector+".yaml"),
		filepath.Join(repoRoot, ".cooperations", localDir, selector+".yaml"),
		filepath.Join(repoRoot, "cooperations", selector+".yaml"),
		filepath.Join(repoRoot, ".cooperations", selector+".yaml"),
	}
	if localDir == "project-policies" {
		localCandidates = append([]string{
			filepath.Join(repoRoot, "cooperations", "project-policy.yaml"),
			filepath.Join(repoRoot, ".cooperations", "project-policy.yaml"),
		}, localCandidates...)
	}
	for _, candidate := range localCandidates {
		if selector == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return resolvedConfigPath{Path: candidate, Source: "local"}, nil
		}
	}

	builtinPath := pathJoinFS(builtinDir, fallbackFile)
	if _, err := fs.Stat(builtinFlowFS, builtinPath); err != nil {
		return resolvedConfigPath{}, fmt.Errorf("built-in config not found: %s", selector)
	}
	return resolvedConfigPath{Path: builtinPath, Source: "builtin"}, nil
}

func resolveConfigPath(repoRoot string, selector string, localDir string, fallbackFile string, builtinDir string) (string, error) {
	location, err := resolveConfigLocation(repoRoot, selector, localDir, fallbackFile, builtinDir)
	if err != nil {
		return "", err
	}
	return location.Path, nil
}

func loadYAMLDocument(path string, target any) error {
	var data []byte
	var err error
	if strings.HasPrefix(path, "builtins/") {
		data, err = builtinFlowFS.ReadFile(path)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, target); err != nil {
		return fmt.Errorf("parse YAML %s: %w", path, err)
	}
	return nil
}

func validateExecutionBundle(bundle executionBundle) error {
	if strings.TrimSpace(bundle.Flow.ID) == "" {
		return fmt.Errorf("flow id is required")
	}
	if strings.TrimSpace(bundle.Flow.StartAt) == "" {
		return fmt.Errorf("flow %s must define start_at", bundle.Flow.ID)
	}
	if _, ok := bundle.Flow.States[bundle.Flow.StartAt]; !ok {
		return fmt.Errorf("flow %s start_at %q does not exist", bundle.Flow.ID, bundle.Flow.StartAt)
	}
	if len(bundle.Flow.States) == 0 {
		return fmt.Errorf("flow %s must define at least one state", bundle.Flow.ID)
	}
	if strings.TrimSpace(bundle.Profile.ID) == "" {
		return fmt.Errorf("execution profile id is required")
	}
	if bundle.Profile.Sandbox == "" {
		return fmt.Errorf("execution profile %s must declare sandbox", bundle.Profile.ID)
	}
	if strings.TrimSpace(bundle.Policy.ID) == "" {
		return fmt.Errorf("project policy id is required")
	}

	rolePolicies := make(map[types.Role]RolePolicy, len(bundle.Policy.Roles))
	for rawRole, policy := range bundle.Policy.Roles {
		role, err := parseRole(rawRole)
		if err != nil {
			return err
		}
		if role == types.RoleHuman || role == types.RoleSystem {
			continue
		}
		if err := validateRolePolicy(role, policy); err != nil {
			return err
		}
		rolePolicies[role] = policy
	}

	for stateID, state := range bundle.Flow.States {
		if err := validateFlowState(bundle, rolePolicies, stateID, state, false); err != nil {
			return err
		}
	}

	return nil
}

func validateRolePolicy(role types.Role, policy RolePolicy) error {
	if policy.ManualOnly {
		return nil
	}
	if policy.DefaultAssignment.Provider == "" && len(policy.FallbackAssignments) == 0 {
		return fmt.Errorf("role %s must define a default or fallback assignment", role)
	}
	assignments := append([]ModelAssignment(nil), policy.AllowedAssignments...)
	assignments = append(assignments, policy.DefaultAssignment)
	assignments = append(assignments, policy.FallbackAssignments...)
	for _, assignment := range assignments {
		if assignment.Provider == "" && assignment.Model == "" {
			continue
		}
		if normalizeAssignmentProvider(assignment.Provider) == "" {
			return fmt.Errorf("role %s has unsupported provider %q", role, assignment.Provider)
		}
		if strings.TrimSpace(assignment.Model) == "" {
			return fmt.Errorf("role %s assignment must define model", role)
		}
	}
	if len(policy.AllowedAssignments) > 0 && policy.DefaultAssignment.Provider != "" {
		allowed := false
		for _, assignment := range policy.AllowedAssignments {
			if sameAssignment(assignment, policy.DefaultAssignment) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("role %s default assignment must appear in allowed_assignments", role)
		}
	}
	return nil
}

func validateFlowState(bundle executionBundle, rolePolicies map[types.Role]RolePolicy, stateID string, state FlowState, branch bool) error {
	switch state.Type {
	case FlowStateAgent:
		role, err := parseRole(state.Role)
		if err != nil {
			return fmt.Errorf("state %s: %w", stateID, err)
		}
		policy, ok := rolePolicies[role]
		if !ok {
			return fmt.Errorf("state %s uses role %q not declared in project policy", stateID, state.Role)
		}
		if policy.ManualOnly {
			return fmt.Errorf("state %s uses manual-only role %q as an agent step", stateID, state.Role)
		}
	case FlowStateShell:
		if !bundle.Profile.Policy.AllowShellSteps {
			return fmt.Errorf("state %s requires shell steps but profile %s disallows them", stateID, bundle.Profile.ID)
		}
		if len(state.Command) == 0 {
			return fmt.Errorf("state %s shell command cannot be empty", stateID)
		}
		if state.Privileged && (!bundle.Profile.Policy.AllowPrivilegedShell || !bundle.Policy.Policy.AllowPrivilegedShell) {
			return fmt.Errorf("state %s requests privileged shell but policy/profile do not allow it", stateID)
		}
	case FlowStateMCP:
		if !bundle.Profile.Policy.AllowMCPSteps {
			return fmt.Errorf("state %s requires mcp steps but profile %s disallows them", stateID, bundle.Profile.ID)
		}
		if strings.TrimSpace(state.Server) == "" || strings.TrimSpace(state.Tool) == "" {
			return fmt.Errorf("state %s mcp step requires server and tool", stateID)
		}
	case FlowStateApproval:
		if len(state.Options) == 0 {
			state.Options = []string{"approve", "return-to-step", "reject"}
		}
	case FlowStateChoice:
		if len(state.Cases) == 0 {
			return fmt.Errorf("state %s choice step requires at least one case", stateID)
		}
	case FlowStateWait:
		if strings.TrimSpace(state.Duration) == "" {
			return fmt.Errorf("state %s wait step requires duration", stateID)
		}
	case FlowStateParallel:
		if !bundle.Profile.Policy.AllowParallel {
			return fmt.Errorf("state %s requires parallel steps but profile %s disallows them", stateID, bundle.Profile.ID)
		}
		if len(state.Branches) == 0 {
			return fmt.Errorf("state %s parallel step requires at least one branch", stateID)
		}
		for branchID, branchState := range state.Branches {
			if err := validateFlowState(bundle, rolePolicies, stateID+"."+branchID, branchState, true); err != nil {
				return err
			}
		}
	case FlowStateCompensation:
		if strings.TrimSpace(state.Run) == "" {
			return fmt.Errorf("state %s compensation step requires run target", stateID)
		}
	case FlowStateReport:
		if len(state.Sections) == 0 {
			return fmt.Errorf("state %s report step requires sections", stateID)
		}
	case FlowStateArtifact:
		if strings.TrimSpace(state.Artifact) == "" {
			return fmt.Errorf("state %s artifact step requires artifact name", stateID)
		}
	case FlowStateSucceed, FlowStateFail:
		// terminal states
	default:
		return fmt.Errorf("state %s has unsupported type %q", stateID, state.Type)
	}

	if !branch {
		if err := validateStateTransitions(bundle.Flow, stateID, state); err != nil {
			return err
		}
	}
	for _, rule := range state.Catch {
		if _, ok := bundle.Flow.States[rule.Next]; !ok {
			return fmt.Errorf("state %s catch target %q does not exist", stateID, rule.Next)
		}
	}
	return nil
}

func validateStateTransitions(flow FlowDefinition, stateID string, state FlowState) error {
	if next := strings.TrimSpace(state.Next); next != "" {
		if _, ok := flow.States[next]; !ok {
			return fmt.Errorf("state %s next target %q does not exist", stateID, next)
		}
	}
	for outcome, next := range state.On {
		if _, ok := flow.States[next]; !ok {
			return fmt.Errorf("state %s outcome %q target %q does not exist", stateID, outcome, next)
		}
	}
	if state.Type == FlowStateChoice {
		for _, choice := range state.Cases {
			if _, ok := flow.States[choice.Next]; !ok {
				return fmt.Errorf("state %s choice target %q does not exist", stateID, choice.Next)
			}
		}
		if state.Default != "" {
			if _, ok := flow.States[state.Default]; !ok {
				return fmt.Errorf("state %s default target %q does not exist", stateID, state.Default)
			}
		}
	}
	if state.Type == FlowStateApproval && state.ReturnTo != "" {
		if _, ok := flow.States[state.ReturnTo]; !ok {
			return fmt.Errorf("state %s return_to target %q does not exist", stateID, state.ReturnTo)
		}
	}
	if state.Type == FlowStateCompensation {
		if _, ok := flow.States[state.Run]; !ok {
			return fmt.Errorf("state %s compensation run target %q does not exist", stateID, state.Run)
		}
	}
	return nil
}

func sameAssignment(a ModelAssignment, b ModelAssignment) bool {
	return normalizeAssignmentProvider(a.Provider) == normalizeAssignmentProvider(b.Provider) &&
		strings.TrimSpace(a.Model) == strings.TrimSpace(b.Model) &&
		strings.TrimSpace(a.ReasoningEffort) == strings.TrimSpace(b.ReasoningEffort)
}

func normalizeAssignmentProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "codex", "codex-cli":
		return string(types.ModelCodexCLI)
	case "claude", "claude-cli":
		return string(types.ModelClaudeCLI)
	default:
		return ""
	}
}

func resolveChoiceValue(state map[string]any, req types.TaskRequest, task types.Task, artifacts types.HArtifacts, ref string) any {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	parts := strings.Split(ref, ".")
	if len(parts) == 0 {
		return nil
	}

	var current any
	startIdx := 1
	switch parts[0] {
	case "state":
		current = state
	case "input":
		current = req.Inputs
	case "task":
		current = map[string]any{
			"id":           task.ID,
			"description":  task.Description,
			"status":       task.Status,
			"sandbox":      task.Sandbox,
			"capabilities": task.Capabilities,
			"flow":         task.Flow,
			"profile":      task.Profile,
			"policy":       task.Policy,
		}
	case "artifacts":
		current = artifactsToMap(artifacts)
	default:
		current = state
		startIdx = 0
	}

	for _, part := range parts[startIdx:] {
		switch typed := current.(type) {
		case map[string]any:
			current = typed[part]
		case map[string]string:
			current = typed[part]
		default:
			return nil
		}
	}
	return current
}

func resolveInputMap(raw map[string]any, state map[string]any, req types.TaskRequest, task types.Task, artifacts types.HArtifacts) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]any, len(raw))
	for key, value := range raw {
		out[key] = resolveConfigValue(value, state, req, task, artifacts)
	}
	return out
}

func resolveConfigValue(value any, state map[string]any, req types.TaskRequest, task types.Task, artifacts types.HArtifacts) any {
	switch typed := value.(type) {
	case string:
		if strings.HasPrefix(typed, "$ref:") {
			return resolveChoiceValue(state, req, task, artifacts, strings.TrimPrefix(typed, "$ref:"))
		}
		return typed
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, resolveConfigValue(item, state, req, task, artifacts))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = resolveConfigValue(item, state, req, task, artifacts)
		}
		return out
	default:
		return value
	}
}

func artifactsToMap(artifacts types.HArtifacts) map[string]any {
	out := map[string]any{}
	if artifacts.DesignDoc != "" {
		out["design_doc"] = artifacts.DesignDoc
	}
	if len(artifacts.Interfaces) > 0 {
		out["interfaces"] = slices.Clone(artifacts.Interfaces)
	}
	if artifacts.Code != "" {
		out["code"] = artifacts.Code
	}
	if artifacts.ReviewFeedback != "" {
		out["review_feedback"] = artifacts.ReviewFeedback
	}
	if artifacts.Notes != "" {
		out["notes"] = artifacts.Notes
	}
	if len(artifacts.Reports) > 0 {
		reportMap := make(map[string]any, len(artifacts.Reports))
		for key, value := range artifacts.Reports {
			reportMap[key] = value
		}
		out["reports"] = reportMap
	}
	if len(artifacts.Data) > 0 {
		dataMap := make(map[string]any, len(artifacts.Data))
		for key, value := range artifacts.Data {
			dataMap[key] = value
		}
		out["data"] = dataMap
	}
	return out
}

func resolveOutcomeTarget(state FlowState, outcome string) string {
	if next, ok := state.On[outcome]; ok {
		return next
	}
	return state.Next
}

func valueMatches(actual any, expected any) bool {
	if reflect.DeepEqual(actual, expected) {
		return true
	}
	return fmt.Sprint(actual) == fmt.Sprint(expected)
}

func pathJoinFS(parts ...string) string {
	trimmed := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.Trim(part, "/"); part != "" {
			trimmed = append(trimmed, part)
		}
	}
	return strings.Join(trimmed, "/")
}

func lookupBinary(binary string) (string, error) {
	if strings.TrimSpace(binary) == "" {
		return "", fmt.Errorf("binary path is empty")
	}
	path, err := exec.LookPath(binary)
	if err != nil {
		return "", err
	}
	return path, nil
}

func probeBinary(path string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("probe timed out")
		}
		return err
	}
	return nil
}
