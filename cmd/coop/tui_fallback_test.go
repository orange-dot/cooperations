package main

import (
	"bytes"
	"strings"
	"testing"

	"cooperations/internal/tui"
	"cooperations/internal/tui/stream"
	"cooperations/internal/tui/views"
)

func TestConsumePlainWorkflowStream(t *testing.T) {
	s := stream.NewWorkflowStream()
	var out bytes.Buffer
	done := make(chan plainStreamState, 1)

	go func() {
		done <- consumePlainWorkflowStream(s, &out)
	}()

	s.SendProgress(stream.ProgressUpdate{
		Percent: 0,
		Stage:   "Starting",
		Message: "Running task: summarize repo",
	})
	s.SendHandoff(stream.HandoffEvent{
		From:   "navigator",
		To:     "reviewer",
		Reason: "Need a short review summary",
	})
	s.SendLog(stream.AgentLogEntry{
		AgentRole: "reviewer",
		Level:     "info",
		Message:   "Summarized the repository",
	})
	s.SignalDone()

	state := <-done
	if state.lastAction != "Running task: summarize repo" {
		t.Fatalf("lastAction = %q", state.lastAction)
	}
	if !strings.Contains(state.lastEvent, "reviewer: Summarized the repository") {
		t.Fatalf("lastEvent = %q", state.lastEvent)
	}

	got := out.String()
	for _, want := range []string{
		"-> [  0%] Starting: Running task: summarize repo",
		"-> handoff navigator -> reviewer (Need a short review summary)",
		"-> reviewer: Summarized the repository",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q\n%s", want, got)
		}
	}
}

func TestPrintFallbackSummary(t *testing.T) {
	var out bytes.Buffer
	summary := tui.WorkflowResultSummary{
		Success:         true,
		Description:     "Summarize repo",
		TaskID:          "task-123",
		Status:          "completed",
		Sandbox:         "read-only",
		SummaryPath:     "generated/task-123/README.md",
		PrimaryArtifact: "generated/task-123/design.md",
		Artifacts: []views.ResultArtifact{
			{Label: "Design Document", Path: "generated/task-123/design.md"},
		},
		SummaryText: "Workflow completed successfully.\nTask: Summarize repo",
	}

	printFallbackSummary(&out, summary)
	got := out.String()
	for _, want := range []string{
		"[COMPLETE] Summarize repo",
		"Task ID: task-123",
		"Summary: generated/task-123/README.md",
		"Main artifact: generated/task-123/design.md",
		"Summary",
		"Workflow completed successfully.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q\n%s", want, got)
		}
	}
}
