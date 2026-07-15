package orchestrator

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cooperations/internal/types"
)

// ConfigCatalogEntry describes one discoverable flow/profile/policy definition.
type ConfigCatalogEntry struct {
	ID               string `json:"id"`
	Name             string `json:"name,omitempty"`
	Kind             string `json:"kind"`
	Source           string `json:"source"`
	Path             string `json:"path"`
	OverridesBuiltin bool   `json:"overrides_builtin,omitempty"`
	Error            string `json:"error,omitempty"`
}

// ConfigCatalog is the discoverable set of built-in and local configs.
type ConfigCatalog struct {
	Flows    []ConfigCatalogEntry `json:"flows"`
	Profiles []ConfigCatalogEntry `json:"profiles"`
	Policies []ConfigCatalogEntry `json:"policies"`
}

// ResolvedFlowDefinition is a fully loaded flow plus its source metadata.
type ResolvedFlowDefinition struct {
	ID     string         `json:"id"`
	Source string         `json:"source"`
	Path   string         `json:"path"`
	Flow   FlowDefinition `json:"flow"`
}

// ResolvedExecutionProfile is a fully loaded execution profile plus source metadata.
type ResolvedExecutionProfile struct {
	ID      string           `json:"id"`
	Source  string           `json:"source"`
	Path    string           `json:"path"`
	Profile ExecutionProfile `json:"profile"`
}

// ResolvedProjectPolicy is a fully loaded project policy plus source metadata.
type ResolvedProjectPolicy struct {
	ID     string                `json:"id"`
	Source string                `json:"source"`
	Path   string                `json:"path"`
	Policy ProjectPolicyDocument `json:"policy"`
}

// TaskPreview describes the resolved flow/profile/policy combination for a task.
type TaskPreview struct {
	EffectiveRequest types.TaskRequest        `json:"effective_request"`
	Flow             ResolvedFlowDefinition   `json:"flow"`
	Profile          ResolvedExecutionProfile `json:"profile"`
	Policy           ResolvedProjectPolicy    `json:"policy"`
	StartState       string                   `json:"start_state"`
	StartRole        types.Role               `json:"start_role"`
	StateTypes       []FlowStateType          `json:"state_types"`
}

// ValidationStatus is the status of one preflight check.
type ValidationStatus string

const (
	ValidationPass ValidationStatus = "pass"
	ValidationWarn ValidationStatus = "warn"
	ValidationFail ValidationStatus = "fail"
)

// ValidationCheck is one human- and machine-readable validation result.
type ValidationCheck struct {
	Name    string           `json:"name"`
	Status  ValidationStatus `json:"status"`
	Summary string           `json:"summary"`
	Detail  string           `json:"detail,omitempty"`
}

// ValidationOptions controls optional preflight behavior.
type ValidationOptions struct {
	Probe bool `json:"probe"`
}

// ValidationReport captures the result of config and runtime preflight checks.
type ValidationReport struct {
	Overall ValidationStatus  `json:"overall"`
	Preview TaskPreview       `json:"preview"`
	Checks  []ValidationCheck `json:"checks"`
}

// TaskTemplateOptions controls generated task-file shape.
type TaskTemplateOptions struct {
	Flow         string `json:"flow,omitempty"`
	Profile      string `json:"profile,omitempty"`
	Policy       string `json:"policy,omitempty"`
	Description  string `json:"description,omitempty"`
	SeedApproval string `json:"seed_approval,omitempty"`
	ApprovalNote string `json:"approval_note,omitempty"`
}

// DiscoverConfigCatalog lists built-ins and detected local overrides.
func DiscoverConfigCatalog(repoRoot string) (ConfigCatalog, error) {
	builtinFlows, err := discoverBuiltinEntries("builtins/flows", "flow")
	if err != nil {
		return ConfigCatalog{}, err
	}
	builtinProfiles, err := discoverBuiltinEntries("builtins/profiles", "profile")
	if err != nil {
		return ConfigCatalog{}, err
	}
	builtinPolicies, err := discoverBuiltinEntries("builtins/project-policies", "policy")
	if err != nil {
		return ConfigCatalog{}, err
	}

	builtinFlowIDs := entryIDSet(builtinFlows)
	builtinProfileIDs := entryIDSet(builtinProfiles)
	builtinPolicyIDs := entryIDSet(builtinPolicies)

	localFlows := discoverLocalEntries(repoRoot, "flow", builtinFlowIDs)
	localProfiles := discoverLocalEntries(repoRoot, "profile", builtinProfileIDs)
	localPolicies := discoverLocalEntries(repoRoot, "policy", builtinPolicyIDs)

	return ConfigCatalog{
		Flows:    append(builtinFlows, localFlows...),
		Profiles: append(builtinProfiles, localProfiles...),
		Policies: append(builtinPolicies, localPolicies...),
	}, nil
}

// DescribeFlow resolves one flow definition and its source metadata.
func DescribeFlow(repoRoot string, selector string) (ResolvedFlowDefinition, error) {
	location, err := resolveConfigLocation(repoRoot, selector, "flows", selector+".yaml", "builtins/flows")
	if err != nil {
		return ResolvedFlowDefinition{}, err
	}
	var doc FlowDocument
	if err := loadYAMLDocument(location.Path, &doc); err != nil {
		return ResolvedFlowDefinition{}, err
	}
	id := strings.TrimSpace(doc.Flow.ID)
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(location.Path), filepath.Ext(location.Path))
		doc.Flow.ID = id
	}
	return ResolvedFlowDefinition{
		ID:     id,
		Source: location.Source,
		Path:   location.Path,
		Flow:   doc.Flow,
	}, nil
}

// DescribeExecutionProfile resolves one execution profile and its source metadata.
func DescribeExecutionProfile(repoRoot string, selector string) (ResolvedExecutionProfile, error) {
	location, err := resolveConfigLocation(repoRoot, selector, "profiles", selector+".yaml", "builtins/profiles")
	if err != nil {
		return ResolvedExecutionProfile{}, err
	}
	var doc ExecutionProfileDocument
	if err := loadYAMLDocument(location.Path, &doc); err != nil {
		return ResolvedExecutionProfile{}, err
	}
	id := strings.TrimSpace(doc.Profile.ID)
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(location.Path), filepath.Ext(location.Path))
		doc.Profile.ID = id
	}
	if doc.Profile.Sandbox != "" {
		sandbox, err := NormalizeSandboxMode(string(doc.Profile.Sandbox))
		if err != nil {
			return ResolvedExecutionProfile{}, err
		}
		doc.Profile.Sandbox = sandbox
	}
	return ResolvedExecutionProfile{
		ID:      id,
		Source:  location.Source,
		Path:    location.Path,
		Profile: doc.Profile,
	}, nil
}

// DescribeProjectPolicy resolves one project policy and its source metadata.
func DescribeProjectPolicy(repoRoot string, selector string) (ResolvedProjectPolicy, error) {
	filename := selector + ".yaml"
	if strings.TrimSpace(selector) == "" {
		selector = defaultPolicyID
		filename = "default_local.yaml"
	}
	if selector == defaultPolicyID {
		filename = "default_local.yaml"
	}
	location, err := resolveConfigLocation(repoRoot, selector, "project-policies", filename, "builtins/project-policies")
	if err != nil {
		return ResolvedProjectPolicy{}, err
	}
	var doc ProjectPolicyDocument
	if err := loadYAMLDocument(location.Path, &doc); err != nil {
		return ResolvedProjectPolicy{}, err
	}
	id := strings.TrimSpace(doc.ID)
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(location.Path), filepath.Ext(location.Path))
		doc.ID = id
	}
	return ResolvedProjectPolicy{
		ID:     id,
		Source: location.Source,
		Path:   location.Path,
		Policy: doc,
	}, nil
}

// PreviewTaskSelection resolves the flow/profile/policy combination without checking executor availability.
func PreviewTaskSelection(repoRoot string, req types.TaskRequest) (TaskPreview, error) {
	normalized, err := NormalizeTaskRequest(req)
	if err != nil {
		return TaskPreview{}, err
	}

	bundle, err := resolveExecutionBundle(repoRoot, normalized)
	if err != nil {
		return TaskPreview{}, err
	}
	normalized, err = applyExecutionProfile(normalized, bundle.Profile)
	if err != nil {
		return TaskPreview{}, err
	}
	if strings.TrimSpace(normalized.Flow) == "" {
		normalized.Flow = bundle.Flow.ID
	}
	if strings.TrimSpace(normalized.Profile) == "" {
		normalized.Profile = bundle.Profile.ID
	}
	if strings.TrimSpace(normalized.Policy) == "" {
		normalized.Policy = bundle.Policy.ID
	}

	flow, err := DescribeFlow(repoRoot, normalized.Flow)
	if err != nil {
		return TaskPreview{}, err
	}
	profile, err := DescribeExecutionProfile(repoRoot, normalized.Profile)
	if err != nil {
		return TaskPreview{}, err
	}
	policy, err := DescribeProjectPolicy(repoRoot, normalized.Policy)
	if err != nil {
		return TaskPreview{}, err
	}

	stateTypes := make([]FlowStateType, 0, len(bundle.Flow.States))
	seenTypes := map[FlowStateType]struct{}{}
	walkFlowStates(bundle.Flow, func(_ string, state FlowState) {
		if _, ok := seenTypes[state.Type]; ok {
			return
		}
		seenTypes[state.Type] = struct{}{}
		stateTypes = append(stateTypes, state.Type)
	})
	slices.Sort(stateTypes)

	return TaskPreview{
		EffectiveRequest: normalized,
		Flow:             flow,
		Profile:          profile,
		Policy:           policy,
		StartState:       bundle.Flow.StartAt,
		StartRole:        roleForState(bundle.Flow.States[bundle.Flow.StartAt]),
		StateTypes:       stateTypes,
	}, nil
}

// ValidateTaskConfiguration runs fail-closed config and runtime preflight checks.
func ValidateTaskConfiguration(repoRoot string, req types.TaskRequest, opts ValidationOptions) (ValidationReport, error) {
	report := ValidationReport{}
	preview, err := PreviewTaskSelection(repoRoot, req)
	if err != nil {
		return report, err
	}
	report.Preview = preview

	checks := []ValidationCheck{
		{Name: "flow", Status: ValidationPass, Summary: fmt.Sprintf("resolved flow %s", preview.Flow.ID), Detail: preview.Flow.Path},
		{Name: "profile", Status: ValidationPass, Summary: fmt.Sprintf("resolved execution profile %s", preview.Profile.ID), Detail: preview.Profile.Path},
		{Name: "policy", Status: ValidationPass, Summary: fmt.Sprintf("resolved project policy %s", preview.Policy.ID), Detail: preview.Policy.Path},
		{Name: "bundle", Status: ValidationPass, Summary: "flow/profile/policy bundle validated successfully"},
	}

	if strings.TrimSpace(preview.EffectiveRequest.Description) == "" {
		checks = append(checks, ValidationCheck{
			Name:    "task_description",
			Status:  ValidationWarn,
			Summary: "task description is empty",
			Detail:  "validation can continue without a description, but `coop run` still requires one",
		})
	} else {
		checks = append(checks, ValidationCheck{
			Name:    "task_description",
			Status:  ValidationPass,
			Summary: "task description is present",
		})
	}

	checks = append(checks, availabilityChecks(preview, opts.Probe)...)
	checks = append(checks, approvalChecks(preview)...)
	checks = append(checks, mcpChecks(preview, opts.Probe)...)

	report.Checks = checks
	report.Overall = summarizeValidationChecks(checks)
	return report, nil
}

// GenerateTaskTemplate produces a starter YAML task contract for one flow.
func GenerateTaskTemplate(repoRoot string, opts TaskTemplateOptions) (types.TaskRequest, error) {
	req := types.TaskRequest{
		Description: strings.TrimSpace(opts.Description),
		Flow:        strings.TrimSpace(opts.Flow),
		Profile:     strings.TrimSpace(opts.Profile),
		Policy:      strings.TrimSpace(opts.Policy),
	}
	if req.Description == "" {
		req.Description = defaultTaskDescription(req.Flow)
	}

	preview, err := PreviewTaskSelection(repoRoot, req)
	if err != nil {
		return types.TaskRequest{}, err
	}
	template := preview.EffectiveRequest
	template.Description = req.Description
	template.Inputs = defaultTaskInputs(preview.Flow.ID)

	seedDecision := strings.ToLower(strings.TrimSpace(opts.SeedApproval))
	if seedDecision != "" {
		template.Approvals = make(map[string]types.ApprovalDecision)
		for stateID, state := range preview.Flow.Flow.States {
			if state.Type != FlowStateApproval {
				continue
			}
			template.Approvals[stateID] = types.ApprovalDecision{
				Decision: seedDecision,
				Note:     strings.TrimSpace(opts.ApprovalNote),
				ReturnTo: strings.TrimSpace(state.ReturnTo),
			}
		}
	}

	return template, nil
}

func discoverBuiltinEntries(dir string, kind string) ([]ConfigCatalogEntry, error) {
	entries, err := fs.ReadDir(builtinFlowFS, dir)
	if err != nil {
		return nil, err
	}

	out := make([]ConfigCatalogEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		path := pathJoinFS(dir, entry.Name())
		out = append(out, catalogEntryFromPath(path, kind, "builtin", false))
	}
	sortCatalogEntries(out)
	return out, nil
}

func discoverLocalEntries(repoRoot string, kind string, builtinIDs map[string]struct{}) []ConfigCatalogEntry {
	paths := discoverLocalConfigPaths(repoRoot, kind)
	out := make([]ConfigCatalogEntry, 0, len(paths))
	for _, path := range paths {
		entry := catalogEntryFromPath(path, kind, "local", false)
		if _, ok := builtinIDs[entry.ID]; ok && entry.ID != "" {
			entry.OverridesBuiltin = true
		}
		out = append(out, entry)
	}
	sortCatalogEntries(out)
	return out
}

func discoverLocalConfigPaths(repoRoot string, kind string) []string {
	paths := []string{}
	globs := []string{}
	switch kind {
	case "flow":
		globs = []string{
			filepath.Join(repoRoot, "cooperations", "flows", "*.yaml"),
			filepath.Join(repoRoot, ".cooperations", "flows", "*.yaml"),
		}
	case "profile":
		globs = []string{
			filepath.Join(repoRoot, "cooperations", "profiles", "*.yaml"),
			filepath.Join(repoRoot, ".cooperations", "profiles", "*.yaml"),
		}
	case "policy":
		globs = []string{
			filepath.Join(repoRoot, "cooperations", "project-policies", "*.yaml"),
			filepath.Join(repoRoot, ".cooperations", "project-policies", "*.yaml"),
			filepath.Join(repoRoot, "cooperations", "project-policy.yaml"),
			filepath.Join(repoRoot, ".cooperations", "project-policy.yaml"),
		}
	}

	seen := map[string]struct{}{}
	for _, pattern := range globs {
		if strings.Contains(pattern, "*") {
			matches, _ := filepath.Glob(pattern)
			for _, match := range matches {
				if _, ok := seen[match]; ok {
					continue
				}
				seen[match] = struct{}{}
				paths = append(paths, match)
			}
			continue
		}
		if _, err := os.Stat(pattern); err == nil {
			if _, ok := seen[pattern]; ok {
				continue
			}
			seen[pattern] = struct{}{}
			paths = append(paths, pattern)
		}
	}
	slices.Sort(paths)
	return paths
}

func catalogEntryFromPath(path string, kind string, source string, overridesBuiltin bool) ConfigCatalogEntry {
	entry := ConfigCatalogEntry{
		Kind:             kind,
		Source:           source,
		Path:             path,
		OverridesBuiltin: overridesBuiltin,
	}

	switch kind {
	case "flow":
		var doc FlowDocument
		if err := loadYAMLDocument(path, &doc); err != nil {
			entry.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			entry.Error = err.Error()
			return entry
		}
		entry.ID = doc.Flow.ID
		entry.Name = doc.Flow.Name
	case "profile":
		var doc ExecutionProfileDocument
		if err := loadYAMLDocument(path, &doc); err != nil {
			entry.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			entry.Error = err.Error()
			return entry
		}
		entry.ID = doc.Profile.ID
		entry.Name = doc.Profile.Name
	case "policy":
		var doc ProjectPolicyDocument
		if err := loadYAMLDocument(path, &doc); err != nil {
			entry.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			entry.Error = err.Error()
			return entry
		}
		entry.ID = doc.ID
	}

	if strings.TrimSpace(entry.ID) == "" {
		entry.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return entry
}

func entryIDSet(entries []ConfigCatalogEntry) map[string]struct{} {
	out := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.ID == "" {
			continue
		}
		out[entry.ID] = struct{}{}
	}
	return out
}

func sortCatalogEntries(entries []ConfigCatalogEntry) {
	slices.SortFunc(entries, func(a ConfigCatalogEntry, b ConfigCatalogEntry) int {
		if a.ID == b.ID {
			return strings.Compare(a.Path, b.Path)
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func availabilityChecks(preview TaskPreview, probe bool) []ValidationCheck {
	checks := []ValidationCheck{}

	appCfg := DefaultAppConfig()
	runtimeCfg, err := buildAgentRuntime(appCfg, preview.Policy.Policy)
	if err != nil {
		return []ValidationCheck{{
			Name:    "agent_runtime",
			Status:  ValidationFail,
			Summary: "failed to synthesize agent runtime from project policy",
			Detail:  err.Error(),
		}}
	}

	requiredProfiles := requiredAgentProfiles(preview.Flow.Flow, runtimeCfg)
	for profileName, profile := range requiredProfiles {
		checks = append(checks, validateModelProfileAvailability(profileName, profile, probe))
	}

	requiredShellBinaries := requiredShellCommands(preview.Flow.Flow)
	for _, binary := range requiredShellBinaries {
		checks = append(checks, validateBinaryAvailability("shell:"+binary, binary, probe, probeArgsForBinary(binary)))
	}

	if len(requiredProfiles) == 0 && len(requiredShellBinaries) == 0 {
		checks = append(checks, ValidationCheck{
			Name:    "executors",
			Status:  ValidationPass,
			Summary: "flow does not require local agent or shell executors",
		})
	}

	return checks
}

func approvalChecks(preview TaskPreview) []ValidationCheck {
	checks := []ValidationCheck{}
	walkFlowStates(preview.Flow.Flow, func(stateID string, state FlowState) {
		if state.Type != FlowStateApproval {
			return
		}
		if _, ok := preview.EffectiveRequest.Approvals[stateID]; ok {
			checks = append(checks, ValidationCheck{
				Name:    "approval:" + stateID,
				Status:  ValidationPass,
				Summary: fmt.Sprintf("approval state %s has a seeded decision", stateID),
			})
			return
		}
		if strings.TrimSpace(state.IfUnattended) != "" {
			checks = append(checks, ValidationCheck{
				Name:    "approval:" + stateID,
				Status:  ValidationPass,
				Summary: fmt.Sprintf("approval state %s has unattended behavior %q", stateID, state.IfUnattended),
			})
			return
		}
		checks = append(checks, ValidationCheck{
			Name:    "approval:" + stateID,
			Status:  ValidationWarn,
			Summary: fmt.Sprintf("approval state %s requires an interactive surface or seeded decision", stateID),
		})
	})
	return checks
}

func mcpChecks(preview TaskPreview, probe bool) []ValidationCheck {
	checks := []ValidationCheck{}
	walkFlowStates(preview.Flow.Flow, func(stateID string, state FlowState) {
		if state.Type != FlowStateMCP {
			return
		}
		summary := fmt.Sprintf("mcp state %s cannot run through the default CLI runtime yet", stateID)
		detail := fmt.Sprintf("flow expects server=%s tool=%s, but `coop run` does not wire an MCP executor", state.Server, state.Tool)
		if probe {
			detail += "; no deeper probe is available until an MCP executor is wired into the CLI runtime"
		}
		checks = append(checks, ValidationCheck{
			Name:    "mcp:" + stateID,
			Status:  ValidationFail,
			Summary: summary,
			Detail:  detail,
		})
	})
	return checks
}

func summarizeValidationChecks(checks []ValidationCheck) ValidationStatus {
	overall := ValidationPass
	for _, check := range checks {
		switch check.Status {
		case ValidationFail:
			return ValidationFail
		case ValidationWarn:
			overall = ValidationWarn
		}
	}
	return overall
}

func requiredAgentProfiles(flow FlowDefinition, runtimeCfg agentRuntimeConfig) map[string]ModelProfile {
	required := map[string]ModelProfile{}
	walkFlowStates(flow, func(_ string, state FlowState) {
		if state.Type != FlowStateAgent {
			return
		}
		role, err := parseRole(state.Role)
		if err != nil {
			return
		}
		profileName, ok := runtimeCfg.roleProfiles[role]
		if !ok {
			return
		}
		profile, ok := runtimeCfg.modelProfiles[profileName]
		if !ok {
			return
		}
		required[profileName] = profile
	})
	return required
}

func requiredShellCommands(flow FlowDefinition) []string {
	seen := map[string]struct{}{}
	walkFlowStates(flow, func(_ string, state FlowState) {
		if state.Type != FlowStateShell || len(state.Command) == 0 {
			return
		}
		binary := strings.TrimSpace(state.Command[0])
		if binary == "" {
			return
		}
		seen[binary] = struct{}{}
	})
	out := make([]string, 0, len(seen))
	for binary := range seen {
		out = append(out, binary)
	}
	slices.Sort(out)
	return out
}

func validateModelProfileAvailability(profileName string, profile ModelProfile, probe bool) ValidationCheck {
	provider := normalizeProvider(profile.Provider)
	switch provider {
	case string(types.ModelCodexCLI):
		binary := strings.TrimSpace(profile.Codex.BinaryPath)
		if binary == "" {
			binary = os.Getenv("CODEX_CLI_PATH")
		}
		if binary == "" {
			binary = "codex"
		}
		return validateBinaryAvailability("agent:"+profileName, binary, probe, []string{"--help"})
	case string(types.ModelClaudeCLI):
		binary := strings.TrimSpace(profile.Claude.BinaryPath)
		if binary == "" {
			binary = os.Getenv("CLAUDE_CLI_PATH")
		}
		if binary == "" {
			binary = "claude"
		}
		return validateBinaryAvailability("agent:"+profileName, binary, probe, []string{"--help"})
	default:
		return ValidationCheck{
			Name:    "agent:" + profileName,
			Status:  ValidationFail,
			Summary: fmt.Sprintf("profile %s has unsupported provider %q", profileName, profile.Provider),
		}
	}
}

func validateBinaryAvailability(name string, binary string, probe bool, probeArgs []string) ValidationCheck {
	path, err := lookupBinary(binary)
	if err != nil {
		return ValidationCheck{
			Name:    name,
			Status:  ValidationFail,
			Summary: fmt.Sprintf("required binary %q is not available", binary),
			Detail:  err.Error(),
		}
	}

	check := ValidationCheck{
		Name:    name,
		Status:  ValidationPass,
		Summary: fmt.Sprintf("binary %q resolved", binary),
		Detail:  path,
	}
	if !probe {
		return check
	}
	if err := probeBinary(path, probeArgs...); err != nil {
		check.Status = ValidationFail
		check.Summary = fmt.Sprintf("binary %q failed deep probe", binary)
		check.Detail = err.Error()
		return check
	}
	check.Detail = fmt.Sprintf("%s (deep probe passed)", path)
	return check
}

func probeArgsForBinary(binary string) []string {
	switch filepath.Base(binary) {
	case "bash":
		return []string{"--version"}
	default:
		return []string{"--help"}
	}
}

func defaultTaskDescription(flowID string) string {
	switch strings.TrimSpace(flowID) {
	case "recon_assessment":
		return "Assess the listed targets and summarize what the current runtime can inspect."
	case "incident_triage":
		return "Classify the incident, gather context, and prepare the next-action summary."
	default:
		return "Describe the work you want this flow to carry out."
	}
}

func defaultTaskInputs(flowID string) map[string]any {
	switch strings.TrimSpace(flowID) {
	case "recon_assessment":
		return map[string]any{
			"targets": []string{"example.com"},
		}
	case "incident_triage":
		return map[string]any{
			"incident_id": "INC-0001",
			"summary":     "Summarize the incident here.",
			"reporter":    "operator@example.com",
		}
	default:
		return nil
	}
}

func walkFlowStates(flow FlowDefinition, fn func(stateID string, state FlowState)) {
	stateIDs := make([]string, 0, len(flow.States))
	for stateID := range flow.States {
		stateIDs = append(stateIDs, stateID)
	}
	slices.Sort(stateIDs)
	for _, stateID := range stateIDs {
		walkFlowState(stateID, flow.States[stateID], fn)
	}
}

func walkFlowState(stateID string, state FlowState, fn func(stateID string, state FlowState)) {
	fn(stateID, state)
	if len(state.Branches) == 0 {
		return
	}
	branchIDs := make([]string, 0, len(state.Branches))
	for branchID := range state.Branches {
		branchIDs = append(branchIDs, branchID)
	}
	slices.Sort(branchIDs)
	for _, branchID := range branchIDs {
		walkFlowState(stateID+"."+branchID, state.Branches[branchID], fn)
	}
}
