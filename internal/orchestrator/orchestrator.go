package orchestrator

import (
	"context"
	"fmt"
	"os"

	"cooperations/internal/adapters"
	"cooperations/internal/agents"
	coopctx "cooperations/internal/context"
	"cooperations/internal/tui/stream"
	"cooperations/internal/types"
)

// Orchestrator coordinates agents to complete tasks.
type Orchestrator struct {
	router        *Router
	agents        map[types.Role]agents.Agent
	store         *coopctx.Store
	baseConfig    AppConfig
	config        WorkflowConfig
	stream        *stream.WorkflowStream // Optional stream for GUI events
	roleProfiles  map[types.Role]string
	modelProfiles map[string]ModelProfile
	roleTaskTypes map[types.Role]string
	hooks         *HookController // Hook controller for workflow control
	repoRoot      string
	mcpExecutor   MCPExecutor
}

// New creates a new orchestrator with the given configuration.
func New(config WorkflowConfig) (*Orchestrator, error) {
	appCfg := DefaultAppConfig()
	if config.MaxReviewCycles > 0 {
		appCfg.Workflow.MaxReviewCycles = config.MaxReviewCycles
	}
	if len(config.RoleTaskTypes) > 0 {
		appCfg.Workflow.RoleTaskTypes = config.RoleTaskTypes
	}
	return NewFromConfig(appCfg)
}

// NewFromConfig creates a new orchestrator from full app config.
func NewFromConfig(cfg AppConfig) (*Orchestrator, error) {
	cfg = ApplyAppDefaults(cfg)
	// Initialize store
	storeDir := os.Getenv("COOPERATIONS_DIR")
	if storeDir == "" {
		storeDir = ".cooperations"
	}
	generatedDir := os.Getenv("COOPERATIONS_GENERATED_DIR")
	if generatedDir == "" {
		generatedDir = "generated"
	}

	store, err := coopctx.NewStore(storeDir, generatedDir)
	if err != nil {
		return nil, fmt.Errorf("create store: %w", err)
	}

	// Get repository root directory for Codex
	repoRoot, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}

	// Normalize role mappings and task types
	roleProfiles, err := normalizeRoleProfiles(cfg.Roles)
	if err != nil {
		return nil, err
	}
	roleTaskTypes, err := normalizeRoleTaskTypes(cfg.Workflow.RoleTaskTypes)
	if err != nil {
		return nil, err
	}

	return &Orchestrator{
		router:        NewRouter(),
		agents:        make(map[types.Role]agents.Agent),
		store:         store,
		baseConfig:    cfg,
		config:        cfg.Workflow,
		stream:        nil,
		roleProfiles:  roleProfiles,
		modelProfiles: cfg.Models,
		roleTaskTypes: roleTaskTypes,
		hooks:         NewHookController(),
		repoRoot:      repoRoot,
	}, nil
}

// NewWithStream creates a new orchestrator that emits events to the given stream.
func NewWithStream(config WorkflowConfig, ws *stream.WorkflowStream) (*Orchestrator, error) {
	orch, err := New(config)
	if err != nil {
		return nil, err
	}
	orch.stream = ws
	return orch, nil
}

// NewWithStreamFromConfig creates a new orchestrator that emits events to the given stream.
func NewWithStreamFromConfig(cfg AppConfig, ws *stream.WorkflowStream) (*Orchestrator, error) {
	orch, err := NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	orch.stream = ws
	return orch, nil
}

// Run executes a task through the workflow.
func (o *Orchestrator) Run(ctx context.Context, taskDescription string) (types.WorkflowResult, error) {
	return o.RunTask(ctx, types.TaskRequest{Description: taskDescription})
}

// RunTask executes a structured task request through the workflow.
func (o *Orchestrator) RunTask(ctx context.Context, req types.TaskRequest) (types.WorkflowResult, error) {
	// Reset hook controller for new workflow
	o.hooks.Reset()

	// Start control listener if stream is available
	o.startControlListener(ctx)

	req, err := NormalizeTaskRequest(req)
	if err != nil {
		return types.WorkflowResult{}, err
	}

	bundle, err := resolveExecutionBundle(o.repoRoot, req)
	if err != nil {
		return types.WorkflowResult{}, err
	}

	req, err = applyExecutionProfile(req, bundle.Profile)
	if err != nil {
		return types.WorkflowResult{}, err
	}
	req.Profile = bundle.Profile.ID
	req.Flow = bundle.Flow.ID
	req.Policy = bundle.Policy.ID

	if err := ValidateRunnableTaskRequest(req); err != nil {
		return types.WorkflowResult{}, err
	}
	if err := o.configureAgentsForBundle(bundle); err != nil {
		return types.WorkflowResult{}, fmt.Errorf("initialize agents: %w", err)
	}

	// Create task
	task, err := o.store.CreateTask(req)
	if err != nil {
		return types.WorkflowResult{}, fmt.Errorf("create task: %w", err)
	}

	// Update task status
	if err := o.store.UpdateTaskStatus(task.ID, types.TaskStatusInProgress); err != nil {
		return types.WorkflowResult{}, fmt.Errorf("update task status: %w", err)
	}

	// Execute workflow
	result, err := o.executeConfiguredWorkflow(ctx, task, req, bundle)

	// Update final task status
	finalStatus := types.TaskStatusCompleted
	if err != nil || !result.Success {
		finalStatus = types.TaskStatusFailed
	}
	if updateErr := o.store.UpdateTaskStatus(task.ID, finalStatus); updateErr != nil {
		// Log but don't fail
		fmt.Fprintf(os.Stderr, "warning: failed to update task status: %v\n", updateErr)
	}

	return result, err
}

// DryRun shows the routing decision without executing.
func (o *Orchestrator) DryRun(taskDescription string) (types.Role, float64) {
	return o.router.RouteWithConfidence(taskDescription)
}

// GetTask retrieves a task by ID.
func (o *Orchestrator) GetTask(id string) (*types.Task, error) {
	return o.store.GetTask(id)
}

// ListTasks returns all tasks.
func (o *Orchestrator) ListTasks() ([]types.Task, error) {
	return o.store.LoadTasks()
}

// GetHandoffs returns handoffs for a task.
func (o *Orchestrator) GetHandoffs(taskID string) ([]types.Handoff, error) {
	return o.store.LoadHandoffs(taskID)
}

// SetMCPExecutor installs the typed MCP executor used by mcp flow steps.
func (o *Orchestrator) SetMCPExecutor(executor MCPExecutor) {
	o.mcpExecutor = executor
}

func (o *Orchestrator) ensureAgents() error {
	if len(o.agents) > 0 {
		return nil
	}

	cliCache := make(map[string]adapters.CLI)
	agentMap := make(map[types.Role]agents.Agent)

	for role, profileName := range o.roleProfiles {
		profile, ok := o.modelProfiles[profileName]
		if !ok {
			return fmt.Errorf("model profile not found: %s", profileName)
		}

		provider := normalizeProvider(profile.Provider)
		if provider == "" {
			return fmt.Errorf("model profile %s missing provider", profileName)
		}

		cli, ok := cliCache[profileName]
		if !ok {
			var err error
			switch provider {
			case string(types.ModelClaudeCLI):
				cli, err = adapters.NewClaudeCLIWithConfig(profile.Claude)
			case string(types.ModelCodexCLI):
				cli, err = adapters.NewCodexCLIWithConfig(o.repoRoot, profile.Codex)
			default:
				err = fmt.Errorf("unsupported provider: %s", provider)
			}
			if err != nil {
				return err
			}
			cliCache[profileName] = cli
		}

		switch role {
		case types.RoleArchitect:
			agentMap[role] = agents.NewArchitectAgent(cli)
		case types.RoleImplementer:
			agentMap[role] = agents.NewImplementerAgent(cli)
		case types.RoleReviewer:
			agentMap[role] = agents.NewReviewerAgent(cli)
		case types.RoleNavigator:
			agentMap[role] = agents.NewNavigatorAgent(cli)
		}
	}

	if len(agentMap) == 0 {
		return fmt.Errorf("no runnable agent roles configured")
	}

	o.agents = agentMap
	return nil
}

func (o *Orchestrator) configureAgentsForBundle(bundle executionBundle) error {
	runtimeCfg, err := buildAgentRuntime(o.baseConfig, bundle.Policy)
	if err != nil {
		return err
	}
	o.roleProfiles = runtimeCfg.roleProfiles
	o.modelProfiles = runtimeCfg.modelProfiles
	o.agents = nil
	return o.ensureAgents()
}

// Hooks returns the hook controller for external registration.
func (o *Orchestrator) Hooks() *HookController {
	return o.hooks
}

// startControlListener starts a goroutine that forwards stream controls to hooks.
func (o *Orchestrator) startControlListener(ctx context.Context) {
	if o.stream == nil || o.hooks == nil {
		return
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ctrl, ok := <-o.stream.Control:
				if !ok {
					return
				}
				// Convert stream control signal to hook signal
				var sig ControlSignal
				switch ctrl.Signal {
				case stream.ControlStep:
					sig = SignalStep
				case stream.ControlSkip:
					sig = SignalSkip
				case stream.ControlKill:
					sig = SignalKill
				case stream.ControlPause:
					sig = SignalPause
				case stream.ControlResume:
					sig = SignalResume
				}
				if sig != SignalNone {
					o.hooks.SendSignal(sig)
				}
			}
		}
	}()
}
