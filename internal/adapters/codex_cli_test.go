package adapters

import (
	"strings"
	"testing"

	"cooperations/internal/types"
)

func TestCodexCLI_BuildCommandArgsIncludesModelEffortAndSandbox(t *testing.T) {
	cli := &CodexCLI{
		workDir:         "/repo",
		model:           "gpt-5.3-codex",
		reasoningEffort: "medium",
	}

	args, err := cli.buildCommandArgs("implement the feature", types.ExecutionOptions{
		Sandbox: types.SandboxWorkspaceWrite,
	})
	if err != nil {
		t.Fatalf("buildCommandArgs() error = %v", err)
	}

	got := strings.Join(args, " ")
	for _, fragment := range []string{
		"exec",
		"-m gpt-5.3-codex",
		`-c model_reasoning_effort="medium"`,
		"--sandbox workspace-write",
		"--ask-for-approval never",
		"-C /repo",
		"implement the feature",
	} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("command %q does not contain %q", got, fragment)
		}
	}
}

func TestCodexCLI_BuildCommandArgsRequiresSandbox(t *testing.T) {
	cli := &CodexCLI{workDir: "/repo"}

	if _, err := cli.buildCommandArgs("implement the feature", types.ExecutionOptions{}); err == nil {
		t.Fatal("expected error for missing sandbox")
	}
}
