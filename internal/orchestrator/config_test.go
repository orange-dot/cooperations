package orchestrator

import "testing"

func TestApplyAppDefaults_PreservesRuntimeDefaults(t *testing.T) {
	cfg := ApplyAppDefaults(AppConfig{})

	if cfg.Workflow.MaxReviewCycles != 2 {
		t.Fatalf("MaxReviewCycles = %d, want 2", cfg.Workflow.MaxReviewCycles)
	}
	if got := cfg.Roles["implementer"]; got != "implementer_default" {
		t.Fatalf("implementer role profile = %q, want %q", got, "implementer_default")
	}
	if got := cfg.Roles["architect"]; got != "architect_default" {
		t.Fatalf("architect role profile = %q, want %q", got, "architect_default")
	}
	if got := cfg.Models["reviewer_default"].Codex.ModelReasoningEffort; got != "high" {
		t.Fatalf("reviewer effort = %q, want %q", got, "high")
	}
	if got := cfg.Workflow.RoleTaskTypes["reviewer"]; got != "review" {
		t.Fatalf("reviewer task type = %q, want %q", got, "review")
	}
}

func TestNew_DryRunDoesNotRequireCLISetup(t *testing.T) {
	t.Setenv("COOPERATIONS_DIR", t.TempDir())
	t.Setenv("COOPERATIONS_GENERATED_DIR", t.TempDir())
	t.Setenv("CLAUDE_CLI_PATH", "/definitely/missing/claude")
	t.Setenv("CODEX_CLI_PATH", "/definitely/missing/codex")

	orch, err := New(WorkflowConfig{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	role, confidence := orch.DryRun("implement a parser")
	if role == "" {
		t.Fatal("expected non-empty role from dry run")
	}
	if confidence <= 0 {
		t.Fatalf("expected positive confidence, got %v", confidence)
	}
}
