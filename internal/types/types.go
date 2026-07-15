// Package types defines shared types for the cooperations orchestrator.
package types

// Role represents an agent role in the configurable flow runtime.
type Role string

const (
	RoleArchitect   Role = "architect"
	RoleImplementer Role = "implementer"
	RoleReviewer    Role = "reviewer"
	RoleNavigator   Role = "navigator"
	RoleHuman       Role = "human"
	RoleSystem      Role = "system"
)

// Model represents an AI model provider.
type Model string

const (
	ModelClaudeCLI Model = "claude-cli"
	ModelCodexCLI  Model = "codex-cli"
)

// SandboxMode represents the Codex CLI sandbox mode for a task.
type SandboxMode string

const (
	SandboxReadOnly         SandboxMode = "read-only"
	SandboxWorkspaceWrite   SandboxMode = "workspace-write"
	SandboxDangerFullAccess SandboxMode = "danger-full-access"
)

// TaskRequest is the runnable input contract for a task.
type TaskRequest struct {
	Description  string                      `json:"description" yaml:"description"`
	Sandbox      SandboxMode                 `json:"sandbox,omitempty" yaml:"sandbox,omitempty"`
	Capabilities []string                    `json:"capabilities,omitempty" yaml:"capabilities,omitempty"`
	Flow         string                      `json:"flow,omitempty" yaml:"flow,omitempty"`
	Profile      string                      `json:"profile,omitempty" yaml:"profile,omitempty"`
	Policy       string                      `json:"policy,omitempty" yaml:"policy,omitempty"`
	Inputs       map[string]any              `json:"inputs,omitempty" yaml:"inputs,omitempty"`
	Approvals    map[string]ApprovalDecision `json:"approvals,omitempty" yaml:"approvals,omitempty"`
}

// ApprovalDecision is a pre-seeded or collected decision for an approval step.
type ApprovalDecision struct {
	Decision string `json:"decision" yaml:"decision"`
	Note     string `json:"note,omitempty" yaml:"note,omitempty"`
	ReturnTo string `json:"return_to,omitempty" yaml:"return_to,omitempty"`
}

// Task represents a unit of work in the system.
type Task struct {
	ID           string   `json:"id"`
	Description  string   `json:"description"`
	CreatedAt    string   `json:"created_at"`
	Status       string   `json:"status"` // pending, in_progress, completed, failed
	Sandbox      string   `json:"sandbox,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Flow         string   `json:"flow,omitempty"`
	Profile      string   `json:"profile,omitempty"`
	Policy       string   `json:"policy,omitempty"`
}

// TaskStatus constants.
const (
	TaskStatusPending    = "pending"
	TaskStatusInProgress = "in_progress"
	TaskStatusCompleted  = "completed"
	TaskStatusFailed     = "failed"
)

// Handoff represents a context transfer between agents.
type Handoff struct {
	TaskID    string     `json:"task_id" validate:"required"`
	Timestamp string     `json:"timestamp" validate:"required"`
	FromRole  Role       `json:"from_role" validate:"required"`
	ToRole    Role       `json:"to_role" validate:"required"`
	Context   HContext   `json:"context" validate:"required"`
	Artifacts HArtifacts `json:"artifacts"`
	Metadata  HMetadata  `json:"metadata" validate:"required"`
}

// HContext holds the task context passed between agents.
type HContext struct {
	TaskDescription string   `json:"task_description"`
	Requirements    []string `json:"requirements"`
	Constraints     []string `json:"constraints"`
	FilesInScope    []string `json:"files_in_scope"`
	Sandbox         string   `json:"sandbox,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
}

// HArtifacts holds outputs produced by agents.
type HArtifacts struct {
	DesignDoc      string            `json:"design_doc,omitempty"`
	Interfaces     []string          `json:"interfaces,omitempty"`
	Code           string            `json:"code,omitempty"`
	ReviewFeedback string            `json:"review_feedback,omitempty"`
	Notes          string            `json:"notes,omitempty"`
	Reports        map[string]string `json:"reports,omitempty"`
	Data           map[string]any    `json:"data,omitempty"`
}

// HMetadata holds execution metadata.
type HMetadata struct {
	TokensUsed   int      `json:"tokens_used"`
	Model        string   `json:"model"`
	ModelName    string   `json:"model_name,omitempty"`
	ModelProfile string   `json:"model_profile,omitempty"`
	ModelEffort  string   `json:"model_effort,omitempty"`
	DurationMS   int64    `json:"duration_ms"`
	Confidence   float64  `json:"confidence,omitempty"`
	Uncertainty  string   `json:"uncertainty,omitempty"`
	RVRTaskType  string   `json:"rvr_task_type,omitempty"`
	Sandbox      string   `json:"sandbox,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	FlowID       string   `json:"flow_id,omitempty"`
	ProfileID    string   `json:"profile_id,omitempty"`
	PolicyID     string   `json:"policy_id,omitempty"`
	StepID       string   `json:"step_id,omitempty"`
	StepType     string   `json:"step_type,omitempty"`
	Outcome      string   `json:"outcome,omitempty"`
}

// AgentResponse is the output from an agent execution.
type AgentResponse struct {
	Content     string         `json:"content"`
	Artifacts   map[string]any `json:"artifacts"`
	TokensUsed  int            `json:"tokens_used"`
	DurationMS  int64          `json:"duration_ms"`
	Confidence  float64        `json:"confidence,omitempty"`
	Uncertainty string         `json:"uncertainty,omitempty"`
	NextRole    *Role          `json:"next_role,omitempty"`
}

// WorkflowState tracks the current state of a workflow execution.
type WorkflowState struct {
	Task         Task           `json:"task"`
	Handoffs     []Handoff      `json:"handoffs"`
	CurrentRole  Role           `json:"current_role"`
	CurrentState string         `json:"current_state,omitempty"`
	FlowID       string         `json:"flow_id,omitempty"`
	ProfileID    string         `json:"profile_id,omitempty"`
	PolicyID     string         `json:"policy_id,omitempty"`
	ReviewCycles int            `json:"review_cycles"`
	State        map[string]any `json:"state,omitempty"`
}

// WorkflowResult is the final output of a workflow execution.
type WorkflowResult struct {
	Task      Task           `json:"task"`
	Handoffs  []Handoff      `json:"handoffs"`
	Success   bool           `json:"success"`
	Error     string         `json:"error,omitempty"`
	Artifacts HArtifacts     `json:"artifacts"`
	State     map[string]any `json:"state,omitempty"`
}

// CLIResponse is the normalized response from a CLI execution.
type CLIResponse struct {
	Content    string `json:"content"`
	TokensUsed int    `json:"tokens_used"`
	Model      string `json:"model"`
}

// ExecutionOptions carries per-task execution settings to CLI adapters.
type ExecutionOptions struct {
	Sandbox      SandboxMode
	Capabilities []string
}
