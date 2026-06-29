package orchestrator

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"cooperations/internal/types"
)

func writeStepperFixture(t *testing.T, root string) (string, string) {
	t.Helper()
	flowPath := filepath.Join(root, "flow.yaml")
	profilePath := filepath.Join(root, "profile.yaml")
	flow := `version: 1
flow:
  id: n8n_stepper_fixture
  name: n8n Stepper Fixture
  start_at: draft
  states:
    draft:
      type: report
      artifact: draft
      sections:
        - title: Task
          ref: task.description
      next: approve_draft
    approve_draft:
      type: approval
      return_to: draft
      if_unattended: reject
      options:
        - approve
        - return-to-step
        - reject
      on:
        approve: report
        return-to-step: draft
        reject: rejected
    report:
      type: report
      artifact: final_report
      sections:
        - title: Decision
          ref: state.approve_draft.decision
      next: done
    rejected:
      type: fail
      message: rejected by test
    done:
      type: succeed
`
	profile := `version: 1
profile:
  id: n8n_stepper_fixture
  sandbox: read-only
  capabilities: []
  defaults:
    max_review_cycles: 1
    timeout: 1m
  policy:
    allow_parallel: false
    allow_mcp_steps: false
    allow_shell_steps: false
    allow_privileged_shell: false
`
	if err := os.WriteFile(flowPath, []byte(flow), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profilePath, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	return flowPath, profilePath
}

func TestStepperStartAndResumeApproval(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COOPERATIONS_DIR", filepath.Join(root, "cooperations"))
	t.Setenv("COOPERATIONS_GENERATED_DIR", filepath.Join(root, "generated"))
	flowPath, profilePath := writeStepperFixture(t, root)

	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	start, err := orch.StartStepper(context.Background(), types.TaskRequest{
		Description: "exercise durable n8n approval",
		Sandbox:     types.SandboxReadOnly,
		Flow:        flowPath,
		Profile:     profilePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if start.Action != "waiting_approval" {
		t.Fatalf("start action = %s, want waiting_approval", start.Action)
	}
	if start.PendingApproval == nil || start.PendingApproval.StateID != "approve_draft" {
		t.Fatalf("unexpected pending approval: %+v", start.PendingApproval)
	}
	if _, err := os.Stat(start.StepperSnapshot); err != nil {
		t.Fatalf("missing stepper snapshot: %v", err)
	}

	resumeOrch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := resumeOrch.ResumeStepper(context.Background(), start.Task.ID, types.ApprovalDecision{
		Decision: "approve",
		Note:     "ship it",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Action != "completed" || resumed.Task.Status != types.TaskStatusCompleted {
		t.Fatalf("resume result = %+v", resumed)
	}
	if resumed.HandoffCount < 2 {
		t.Fatalf("handoff count = %d, want at least 2", resumed.HandoffCount)
	}
}

func TestStepperEditMapsToReturnToStep(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COOPERATIONS_DIR", filepath.Join(root, "cooperations"))
	t.Setenv("COOPERATIONS_GENERATED_DIR", filepath.Join(root, "generated"))
	flowPath, profilePath := writeStepperFixture(t, root)
	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	start, err := orch.StartStepper(context.Background(), types.TaskRequest{
		Description: "exercise edit decision",
		Sandbox:     types.SandboxReadOnly,
		Flow:        flowPath,
		Profile:     profilePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	resumeOrch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := resumeOrch.ResumeStepper(context.Background(), start.Task.ID, types.ApprovalDecision{
		Decision: "edit",
		Note:     "revise the draft",
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Action != "waiting_approval" {
		t.Fatalf("edit action = %s, want waiting_approval after return-to-step", edited.Action)
	}
	if edited.CurrentState != "approve_draft" {
		t.Fatalf("current state = %s, want approve_draft", edited.CurrentState)
	}
}

func TestStepperRejectsFutureSnapshotSchema(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COOPERATIONS_DIR", filepath.Join(root, "cooperations"))
	t.Setenv("COOPERATIONS_GENERATED_DIR", filepath.Join(root, "generated"))
	flowPath, profilePath := writeStepperFixture(t, root)
	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	start, err := orch.StartStepper(context.Background(), types.TaskRequest{
		Description: "exercise schema rejection",
		Sandbox:     types.SandboxReadOnly,
		Flow:        flowPath,
		Profile:     profilePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(start.StepperSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["schema_version"] = float64(999)
	data, err = json.MarshalIndent(raw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(start.StepperSnapshot, data, 0o644); err != nil {
		t.Fatal(err)
	}
	statusOrch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := statusOrch.StepperStatus(start.Task.ID); err == nil {
		t.Fatal("expected schema version error")
	}
}
