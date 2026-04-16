package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cooperations/internal/tui/stream"
)

func TestLoadTaskResultDataFromSummary(t *testing.T) {
	repoRoot := t.TempDir()
	taskID := "task-123"
	taskDir := filepath.Join(repoRoot, "generated", taskID)
	codeDir := filepath.Join(taskDir, "code")
	if err := os.MkdirAll(codeDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, "design.md"), []byte("# Design\n"), 0644); err != nil {
		t.Fatalf("write design doc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "main.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatalf("write generated code: %v", err)
	}

	summary := `# Task Summary

**ID:** task-123
**Description:** Implement polished result view
**Created:** 2026-04-16T10:00:00Z
**Status:** completed
**Sandbox:** workspace-write

**Capabilities:** skill:playwright, plugin:authorial-player-models

## Artifacts

- [Design Document](design.md)
- [Generated Code](code/)

## Notes

Implemented a richer completion flow with summary and artifact actions.
`
	if err := os.WriteFile(filepath.Join(taskDir, "README.md"), []byte(summary), 0644); err != nil {
		t.Fatalf("write summary: %v", err)
	}

	got := loadTaskResultData(repoRoot, taskID, "", true, "", "", "")
	if got.SummarySource != "generated summary" {
		t.Fatalf("SummarySource = %q, want generated summary", got.SummarySource)
	}
	if got.Description != "Implement polished result view" {
		t.Fatalf("Description = %q", got.Description)
	}
	if got.Sandbox != "workspace-write" {
		t.Fatalf("Sandbox = %q", got.Sandbox)
	}
	if len(got.Capabilities) != 2 {
		t.Fatalf("Capabilities len = %d, want 2", len(got.Capabilities))
	}
	if !strings.Contains(got.SummaryText, "richer completion flow") {
		t.Fatalf("SummaryText = %q, want notes content", got.SummaryText)
	}
	if len(got.Artifacts) != 2 {
		t.Fatalf("Artifacts len = %d, want 2", len(got.Artifacts))
	}
	if got.PrimaryArtifact != "generated/task-123/design.md" {
		t.Fatalf("PrimaryArtifact = %q", got.PrimaryArtifact)
	}
}

func TestLoadTaskResultDataStripsPlannerChatterFromSummary(t *testing.T) {
	repoRoot := t.TempDir()
	taskID := "task-clean-summary"
	taskDir := filepath.Join(repoRoot, "generated", taskID)
	if err := os.MkdirAll(taskDir, 0755); err != nil {
		t.Fatalf("mkdir task dir: %v", err)
	}

	summary := `# Task Summary

**ID:** task-clean-summary
**Description:** Summarize repo
**Status:** completed
**Sandbox:** read-only

**Capabilities:** none

## Artifacts

## Notes

I’m going to inspect the repository and summarize it.
I've got the repo map now and I'm ready to summarize it.
I’ve confirmed the core shape and I’m just packaging the final answer.
I’m doing one quick pass before finalizing the summary.
1. Current State: This repository is a Go-based local-first workflow orchestrator.
NEXT: done
`
	if err := os.WriteFile(filepath.Join(taskDir, "README.md"), []byte(summary), 0644); err != nil {
		t.Fatalf("write summary: %v", err)
	}

	got := loadTaskResultData(repoRoot, taskID, "", true, "", "", "")
	if strings.Contains(got.SummaryText, "I’m going to") || strings.Contains(got.SummaryText, "I've got") || strings.Contains(got.SummaryText, "I’ve confirmed") || strings.Contains(got.SummaryText, "NEXT:") {
		t.Fatalf("SummaryText still contains planner chatter: %q", got.SummaryText)
	}
	if !strings.Contains(got.SummaryText, "1. Current State:") {
		t.Fatalf("SummaryText = %q, want retained substantive summary", got.SummaryText)
	}
}

func TestLoadTaskResultDataFallback(t *testing.T) {
	repoRoot := t.TempDir()
	taskID := "task-fallback"
	storeDir := filepath.Join(repoRoot, ".cooperations")
	if err := os.MkdirAll(storeDir, 0755); err != nil {
		t.Fatalf("mkdir store: %v", err)
	}
	tasksJSON := `[
  {
    "id": "task-fallback",
    "description": "Investigate failing review flow",
    "created_at": "2026-04-16T10:00:00Z",
    "status": "failed",
    "sandbox": "read-only",
    "capabilities": ["skill:srpski-tehnicki-lektor"]
  }
]`
	if err := os.WriteFile(filepath.Join(storeDir, "tasks.json"), []byte(tasksJSON), 0644); err != nil {
		t.Fatalf("write tasks.json: %v", err)
	}

	codeDir := filepath.Join(repoRoot, "generated", taskID, "code")
	if err := os.MkdirAll(filepath.Join(codeDir, "_debug"), 0755); err != nil {
		t.Fatalf("mkdir code dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "notes.txt"), []byte("artifact"), 0644); err != nil {
		t.Fatalf("write code artifact: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "_debug", "raw-output.txt"), []byte("debug"), 0644); err != nil {
		t.Fatalf("write debug artifact: %v", err)
	}

	got := loadTaskResultData(repoRoot, taskID, "", false, "reviewer: analyzing failure", "hook: reviewer", "boom")
	if got.SummarySource != "runtime fallback" {
		t.Fatalf("SummarySource = %q, want runtime fallback", got.SummarySource)
	}
	if got.Description != "Investigate failing review flow" {
		t.Fatalf("Description = %q", got.Description)
	}
	if got.Sandbox != "read-only" {
		t.Fatalf("Sandbox = %q", got.Sandbox)
	}
	if len(got.Capabilities) != 1 || got.Capabilities[0] != "skill:srpski-tehnicki-lektor" {
		t.Fatalf("Capabilities = %#v", got.Capabilities)
	}
	if !strings.Contains(got.SummaryText, "Workflow ended with an error.") {
		t.Fatalf("SummaryText = %q", got.SummaryText)
	}
	if !strings.Contains(got.SummaryText, "Error: boom") {
		t.Fatalf("SummaryText = %q, want error", got.SummaryText)
	}
	if got.PrimaryArtifact != "generated/task-fallback/code/notes.txt" {
		t.Fatalf("PrimaryArtifact = %q", got.PrimaryArtifact)
	}
}

func TestHandleStreamEventTransitionsToCompletionView(t *testing.T) {
	repoRoot := t.TempDir()
	taskID := "task-complete"
	taskDir := filepath.Join(repoRoot, "generated", taskID)
	if err := os.MkdirAll(taskDir, 0755); err != nil {
		t.Fatalf("mkdir task dir: %v", err)
	}
	summary := `# Task Summary

**ID:** task-complete
**Description:** Summarize repo
**Status:** completed
**Sandbox:** read-only

**Capabilities:** none

## Artifacts

## Notes

Read the repository and summarized it.
`
	if err := os.WriteFile(filepath.Join(taskDir, "README.md"), []byte(summary), 0644); err != nil {
		t.Fatalf("write summary: %v", err)
	}

	model := NewModel(stream.NewWorkflowStream())
	model.RepoRoot = repoRoot
	model.CurrentTaskID = taskID
	model.TaskDescription = "Summarize repo"
	model.Initialize(120, 40)

	model.handleStreamEvent("done")

	if model.ViewMode != ViewModeCompletion {
		t.Fatalf("ViewMode = %v, want completion", model.ViewMode)
	}
	if model.WorkflowState != WorkflowComplete {
		t.Fatalf("WorkflowState = %v, want complete", model.WorkflowState)
	}
	if model.ResultData == nil {
		t.Fatal("ResultData is nil")
	}
	if model.ResultData.SummarySource != "generated summary" {
		t.Fatalf("SummarySource = %q", model.ResultData.SummarySource)
	}
}

func TestHandleStreamEventTransitionsToErrorView(t *testing.T) {
	model := NewModel(stream.NewWorkflowStream())
	model.RepoRoot = t.TempDir()
	model.TaskDescription = "Broken task"
	model.Initialize(120, 40)

	model.handleStreamEvent(errors.New("adapter exploded"))

	if model.ViewMode != ViewModeError {
		t.Fatalf("ViewMode = %v, want error", model.ViewMode)
	}
	if model.WorkflowState != WorkflowError {
		t.Fatalf("WorkflowState = %v, want error", model.WorkflowState)
	}
	if model.ResultData == nil {
		t.Fatal("ResultData is nil")
	}
	if model.ResultData.LastError != "adapter exploded" {
		t.Fatalf("LastError = %q", model.ResultData.LastError)
	}
	if !strings.Contains(model.ResultData.SummaryText, "Workflow ended with an error.") {
		t.Fatalf("SummaryText = %q", model.ResultData.SummaryText)
	}
}
