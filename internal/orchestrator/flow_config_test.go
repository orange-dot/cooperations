package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cooperations/internal/agents"
	"cooperations/internal/types"
)

type fakeAgent struct {
	role     types.Role
	response types.AgentResponse
	err      error
}

func (f fakeAgent) Role() types.Role {
	return f.role
}

func (f fakeAgent) Execute(ctx context.Context, handoff types.Handoff) (types.AgentResponse, error) {
	return f.response, f.err
}

type stubMCPExecutor struct {
	lastCall MCPToolCall
	result   MCPToolResult
	err      error
}

func (s *stubMCPExecutor) ExecuteMCP(ctx context.Context, call MCPToolCall) (MCPToolResult, error) {
	s.lastCall = call
	return s.result, s.err
}

func TestResolveExecutionBundle_LoadsBuiltins(t *testing.T) {
	bundle, err := resolveExecutionBundle(t.TempDir(), types.TaskRequest{
		Flow:    "software_patch",
		Profile: "default_workspace_write",
		Policy:  "default_local",
	})
	if err != nil {
		t.Fatalf("resolveExecutionBundle() error = %v", err)
	}
	if bundle.Flow.ID != "software_patch" {
		t.Fatalf("flow id = %q, want software_patch", bundle.Flow.ID)
	}
	if bundle.Profile.ID != "default_workspace_write" {
		t.Fatalf("profile id = %q, want default_workspace_write", bundle.Profile.ID)
	}
	if bundle.Policy.ID != "default_local" {
		t.Fatalf("policy id = %q, want default_local", bundle.Policy.ID)
	}
}

func TestResolveExecutionBundle_LocalOverrideFailsClosed(t *testing.T) {
	repoRoot := t.TempDir()
	flowDir := filepath.Join(repoRoot, "cooperations", "flows")
	if err := os.MkdirAll(flowDir, 0755); err != nil {
		t.Fatalf("mkdir flow dir: %v", err)
	}
	flowYAML := `version: 1
flow:
  id: privileged_local
  name: Privileged Local
  start_at: shell_it
  states:
    shell_it:
      type: shell
      privileged: true
      command:
        - bash
        - -lc
        - printf blocked
      next: done
    done:
      type: succeed
`
	if err := os.WriteFile(filepath.Join(flowDir, "privileged_local.yaml"), []byte(flowYAML), 0644); err != nil {
		t.Fatalf("write flow: %v", err)
	}

	_, err := resolveExecutionBundle(repoRoot, types.TaskRequest{
		Flow:    "privileged_local",
		Profile: "default_workspace_write",
		Policy:  "default_local",
	})
	if err == nil || !strings.Contains(err.Error(), "privileged shell") {
		t.Fatalf("expected privileged shell validation error, got %v", err)
	}
}

func TestExecuteConfiguredWorkflow_SoftwarePatch(t *testing.T) {
	t.Setenv("COOPERATIONS_DIR", t.TempDir())
	t.Setenv("COOPERATIONS_GENERATED_DIR", t.TempDir())

	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	orch.agents = map[types.Role]agents.Agent{
		types.RoleArchitect: fakeAgent{
			role: types.RoleArchitect,
			response: types.AgentResponse{
				Content:    "Plan the patch",
				Artifacts:  map[string]any{"design_doc": "Plan the patch"},
				TokensUsed: 10,
			},
		},
		types.RoleImplementer: fakeAgent{
			role: types.RoleImplementer,
			response: types.AgentResponse{
				Content:    "package main\n\nfunc main() {}\nNEXT: done",
				Artifacts:  map[string]any{"code": "package main\n\nfunc main() {}"},
				TokensUsed: 20,
			},
		},
		types.RoleReviewer: fakeAgent{
			role: types.RoleReviewer,
			response: types.AgentResponse{
				Content:    "Summary\n\nVerdict: APPROVED",
				Artifacts:  map[string]any{"review_feedback": "Summary\n\nVerdict: APPROVED"},
				TokensUsed: 15,
			},
		},
	}
	orch.roleProfiles = map[types.Role]string{
		types.RoleArchitect:   "architect_default",
		types.RoleImplementer: "implementer_default",
		types.RoleReviewer:    "reviewer_default",
	}
	orch.modelProfiles = DefaultAppConfig().Models

	req := types.TaskRequest{
		Description: "Implement parser",
		Flow:        "software_patch",
		Profile:     "default_workspace_write",
		Policy:      "default_local",
	}
	req, err = NormalizeTaskRequest(req)
	if err != nil {
		t.Fatalf("NormalizeTaskRequest() error = %v", err)
	}
	bundle, err := resolveExecutionBundle(orch.repoRoot, req)
	if err != nil {
		t.Fatalf("resolveExecutionBundle() error = %v", err)
	}
	req, err = applyExecutionProfile(req, bundle.Profile)
	if err != nil {
		t.Fatalf("applyExecutionProfile() error = %v", err)
	}

	task, err := orch.store.CreateTask(req)
	if err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	result, err := orch.executeConfiguredWorkflow(context.Background(), task, req, bundle)
	if err != nil {
		t.Fatalf("executeConfiguredWorkflow() error = %v", err)
	}
	if !result.Success {
		t.Fatalf("expected success, got %+v", result)
	}
	approveState, ok := result.State["approve"].(map[string]any)
	if !ok {
		t.Fatalf("missing approval state: %#v", result.State)
	}
	if approveState["decision"] != "approve" {
		t.Fatalf("approval decision = %#v, want approve", approveState["decision"])
	}
	if _, ok := result.State["report"].(map[string]any); !ok {
		t.Fatalf("missing report state: %#v", result.State)
	}
	savedState, err := orch.store.LoadWorkflowState(task.ID)
	if err != nil {
		t.Fatalf("LoadWorkflowState() error = %v", err)
	}
	if savedState == nil || savedState.FlowID != "software_patch" {
		t.Fatalf("saved state flow id = %#v", savedState)
	}
}

func TestExecuteMCPFlowState_UsesTypedContract(t *testing.T) {
	t.Setenv("COOPERATIONS_DIR", t.TempDir())
	t.Setenv("COOPERATIONS_GENERATED_DIR", t.TempDir())

	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	stub := &stubMCPExecutor{
		result: MCPToolResult{
			Output: map[string]any{"status": "ok"},
		},
	}
	orch.SetMCPExecutor(stub)

	task := types.Task{
		ID:          "task-mcp",
		Description: "Run MCP step",
		Sandbox:     string(types.SandboxReadOnly),
		Flow:        "recon_assessment",
		Profile:     "recon_conservative",
		Policy:      "default_local",
	}
	execState := flowExecution{
		bundle: executionBundle{
			Flow: FlowDefinition{
				ID: "recon_assessment",
				States: map[string]FlowState{
					"scan": {Type: FlowStateMCP, Server: "recon", Tool: "start_scan", Next: "done"},
					"done": {Type: FlowStateSucceed},
				},
			},
			Profile: ExecutionProfile{ID: "recon_conservative"},
			Policy:  ProjectPolicyDocument{ID: "default_local"},
		},
		request: types.TaskRequest{
			Description: "Run MCP step",
			Inputs: map[string]any{
				"targets": []any{"example.com"},
			},
		},
		state: types.WorkflowState{
			Task:     task,
			Handoffs: []types.Handoff{},
			State:    map[string]any{},
		},
		artifacts: types.HArtifacts{
			Reports: map[string]string{},
			Data:    map[string]any{},
		},
	}

	result, err := orch.executeMCPFlowState(context.Background(), &execState, "scan", FlowState{
		Type:   FlowStateMCP,
		Server: "recon",
		Tool:   "start_scan",
		Input: map[string]any{
			"targets": "$ref:input.targets",
		},
		Next: "done",
	})
	if err != nil {
		t.Fatalf("executeMCPFlowState() error = %v", err)
	}
	if result.next != "done" {
		t.Fatalf("next = %q, want done", result.next)
	}
	if stub.lastCall.Server != "recon" || stub.lastCall.Tool != "start_scan" {
		t.Fatalf("unexpected MCP call: %+v", stub.lastCall)
	}
	targets, ok := stub.lastCall.Input["targets"].([]any)
	if !ok || len(targets) != 1 || targets[0] != "example.com" {
		t.Fatalf("unexpected targets payload: %#v", stub.lastCall.Input["targets"])
	}
}
