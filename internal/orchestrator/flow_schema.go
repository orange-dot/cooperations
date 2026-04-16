package orchestrator

import (
	"context"
	"embed"
	"strings"

	"cooperations/internal/types"
)

//go:embed builtins/flows/*.yaml builtins/profiles/*.yaml builtins/project-policies/*.yaml
var builtinFlowFS embed.FS

const (
	defaultFlowID    = "software_patch"
	defaultProfileID = "default_workspace_write"
	defaultPolicyID  = "default_local"
)

func defaultProfileForFlow(flowID string) string {
	switch strings.TrimSpace(flowID) {
	case "recon_assessment":
		return "recon_conservative"
	case "incident_triage":
		return "incident_conservative"
	default:
		return defaultProfileID
	}
}

// FlowStateType identifies a supported executor or control-flow state.
type FlowStateType string

const (
	FlowStateAgent        FlowStateType = "agent"
	FlowStateShell        FlowStateType = "shell"
	FlowStateMCP          FlowStateType = "mcp"
	FlowStateApproval     FlowStateType = "approval"
	FlowStateChoice       FlowStateType = "choice"
	FlowStateWait         FlowStateType = "wait"
	FlowStateParallel     FlowStateType = "parallel"
	FlowStateCompensation FlowStateType = "compensation"
	FlowStateReport       FlowStateType = "report"
	FlowStateArtifact     FlowStateType = "artifact"
	FlowStateSucceed      FlowStateType = "succeed"
	FlowStateFail         FlowStateType = "fail"
)

// FlowDocument is the root YAML shape for a declarative flow definition.
type FlowDocument struct {
	Version int            `yaml:"version"`
	Flow    FlowDefinition `yaml:"flow"`
}

// FlowDefinition describes one named workflow graph.
type FlowDefinition struct {
	ID      string               `yaml:"id"`
	Name    string               `yaml:"name"`
	StartAt string               `yaml:"start_at"`
	States  map[string]FlowState `yaml:"states"`
}

// FlowState is one declarative workflow node.
type FlowState struct {
	Type  FlowStateType     `yaml:"type"`
	Role  string            `yaml:"role,omitempty"`
	Next  string            `yaml:"next,omitempty"`
	On    map[string]string `yaml:"on,omitempty"`
	Retry *FlowRetryPolicy  `yaml:"retry,omitempty"`
	Catch []FlowCatchRule   `yaml:"catch,omitempty"`
	Input map[string]any    `yaml:"input,omitempty"`
	Value any               `yaml:"value,omitempty"`

	Command      []string             `yaml:"command,omitempty"`
	WorkingDir   string               `yaml:"working_dir,omitempty"`
	Privileged   bool                 `yaml:"privileged,omitempty"`
	StoreAs      string               `yaml:"store_as,omitempty"`
	Server       string               `yaml:"server,omitempty"`
	Tool         string               `yaml:"tool,omitempty"`
	Options      []string             `yaml:"options,omitempty"`
	ReturnTo     string               `yaml:"return_to,omitempty"`
	IfUnattended string               `yaml:"if_unattended,omitempty"`
	Cases        []FlowChoiceCase     `yaml:"cases,omitempty"`
	Default      string               `yaml:"default,omitempty"`
	Duration     string               `yaml:"duration,omitempty"`
	Branches     map[string]FlowState `yaml:"branches,omitempty"`
	Run          string               `yaml:"run,omitempty"`
	Sections     []FlowReportSection  `yaml:"sections,omitempty"`
	Artifact     string               `yaml:"artifact,omitempty"`
	Ref          string               `yaml:"ref,omitempty"`
	Message      string               `yaml:"message,omitempty"`
}

// FlowRetryPolicy controls step retries.
type FlowRetryPolicy struct {
	MaxAttempts int    `yaml:"max_attempts,omitempty"`
	Backoff     string `yaml:"backoff,omitempty"`
}

// FlowCatchRule reroutes execution after a step error.
type FlowCatchRule struct {
	Contains string `yaml:"contains,omitempty"`
	Next     string `yaml:"next"`
}

// FlowChoiceCase routes based on a simple resolved key.
type FlowChoiceCase struct {
	Key    string `yaml:"key"`
	Equals any    `yaml:"equals,omitempty"`
	Next   string `yaml:"next"`
}

// FlowReportSection resolves one line item into a report body.
type FlowReportSection struct {
	Title string `yaml:"title"`
	Ref   string `yaml:"ref,omitempty"`
	Value string `yaml:"value,omitempty"`
}

// ExecutionProfileDocument is the root YAML shape for runtime posture defaults.
type ExecutionProfileDocument struct {
	Version int              `yaml:"version"`
	Profile ExecutionProfile `yaml:"profile"`
}

// ExecutionProfile captures operational defaults and allowances.
type ExecutionProfile struct {
	ID           string                   `yaml:"id"`
	Name         string                   `yaml:"name,omitempty"`
	Sandbox      types.SandboxMode        `yaml:"sandbox,omitempty"`
	Capabilities []string                 `yaml:"capabilities,omitempty"`
	Defaults     ExecutionProfileDefaults `yaml:"defaults,omitempty"`
	Policy       ExecutionProfilePolicy   `yaml:"policy,omitempty"`
}

// ExecutionProfileDefaults holds numerical or timeout defaults.
type ExecutionProfileDefaults struct {
	MaxReviewCycles int    `yaml:"max_review_cycles,omitempty"`
	Timeout         string `yaml:"timeout,omitempty"`
}

// ExecutionProfilePolicy contains allow/deny switches for executor surfaces.
type ExecutionProfilePolicy struct {
	AllowParallel        bool `yaml:"allow_parallel"`
	AllowMCPSteps        bool `yaml:"allow_mcp_steps"`
	AllowShellSteps      bool `yaml:"allow_shell_steps"`
	AllowPrivilegedShell bool `yaml:"allow_privileged_shell"`
}

// ProjectPolicyDocument is the root YAML shape for project-local role governance.
type ProjectPolicyDocument struct {
	Version int                   `yaml:"version"`
	ID      string                `yaml:"id,omitempty"`
	Project ProjectDescriptor     `yaml:"project"`
	Roles   map[string]RolePolicy `yaml:"roles"`
	Policy  ProjectRules          `yaml:"policy"`
}

// ProjectDescriptor identifies the policy scope.
type ProjectDescriptor struct {
	Root string `yaml:"root,omitempty"`
}

// RolePolicy governs assignment choices for one role.
type RolePolicy struct {
	DefaultAssignment   ModelAssignment   `yaml:"default_assignment"`
	AllowedAssignments  []ModelAssignment `yaml:"allowed_assignments,omitempty"`
	FallbackAssignments []ModelAssignment `yaml:"fallback_assignments,omitempty"`
	ManualOnly          bool              `yaml:"manual_only,omitempty"`
}

// ModelAssignment pins provider/model selection for a role.
type ModelAssignment struct {
	Provider        string `yaml:"provider"`
	Model           string `yaml:"model"`
	ReasoningEffort string `yaml:"reasoning_effort,omitempty"`
}

// ProjectRules contains repository-wide governance switches.
type ProjectRules struct {
	AllowPrivilegedShell                    bool `yaml:"allow_privileged_shell"`
	RequireExplicitChoiceWhenDefaultMissing bool `yaml:"require_explicit_choice_when_default_missing"`
}

type executionBundle struct {
	Flow    FlowDefinition
	Profile ExecutionProfile
	Policy  ProjectPolicyDocument
}

type agentRuntimeConfig struct {
	roleProfiles  map[types.Role]string
	modelProfiles map[string]ModelProfile
}

// MCPExecutor runs a typed MCP tool call for mcp workflow states.
type MCPExecutor interface {
	ExecuteMCP(ctx context.Context, call MCPToolCall) (MCPToolResult, error)
}

// MCPToolCall is the typed contract for an mcp workflow step.
type MCPToolCall struct {
	Server string         `json:"server"`
	Tool   string         `json:"tool"`
	Input  map[string]any `json:"input,omitempty"`
}

// MCPToolResult captures a typed MCP step result.
type MCPToolResult struct {
	Output map[string]any `json:"output,omitempty"`
}
