package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"cooperations/internal/logging"
	"cooperations/internal/tui"
	"cooperations/internal/tui/demo"
	"cooperations/internal/tui/stream"
	"cooperations/internal/types"

	"github.com/spf13/cobra"
)

type workflowOutcome struct {
	result types.WorkflowResult
	err    error
}

type plainStreamState struct {
	lastAction  string
	lastEvent   string
	lastPercent int
	lastStage   string
	lastMessage string
}

func sendWorkflowOutcome(outcomeCh chan<- workflowOutcome, outcome workflowOutcome) {
	if outcomeCh == nil {
		return
	}
	select {
	case outcomeCh <- outcome:
	default:
	}
}

func runTUIFallback(cmd *cobra.Command, demoMode bool, req types.TaskRequest, reason error) error {
	errOut := cmd.ErrOrStderr()
	out := cmd.OutOrStdout()
	originalLevel := os.Getenv("LOG_LEVEL")
	if originalLevel == "" {
		originalLevel = "info"
	}
	logging.Setup("error")
	defer logging.Setup(originalLevel)

	fmt.Fprintf(errOut, "[fallback] interactive TUI unavailable: %v\n", reason)
	fmt.Fprintln(errOut, "[fallback] continuing with plain workflow output")

	if demoMode {
		return runPlainDemoFallback(out)
	}
	return runPlainWorkflowFallback(out, req)
}

func runPlainDemoFallback(out io.Writer) error {
	s := stream.NewWorkflowStream()
	reportCh := make(chan plainStreamState, 1)

	fmt.Fprintln(out, "[demo] plain fallback mode")
	go func() {
		reportCh <- consumePlainWorkflowStream(s, out)
	}()
	go demo.Run(s)

	report := <-reportCh
	fmt.Fprintln(out)
	fmt.Fprintln(out, "[complete] demo workflow finished")
	if report.lastEvent != "" {
		fmt.Fprintf(out, "Last event: %s\n", report.lastEvent)
	}
	return nil
}

func runPlainWorkflowFallback(out io.Writer, req types.TaskRequest) error {
	s := stream.NewWorkflowStream()
	reportCh := make(chan plainStreamState, 1)
	outcomeCh := make(chan workflowOutcome, 1)

	fmt.Fprintln(out, "[workflow] plain fallback mode")
	fmt.Fprintf(out, "Task: %s\n", req.Description)
	fmt.Fprintf(out, "Sandbox: %s\n", req.Sandbox)
	if len(req.Capabilities) > 0 {
		fmt.Fprintf(out, "Capabilities: %s\n", strings.Join(req.Capabilities, ", "))
	} else {
		fmt.Fprintln(out, "Capabilities: none")
	}
	fmt.Fprintln(out)

	go func() {
		reportCh <- consumePlainWorkflowStream(s, out)
	}()
	go runTUIWorkflow(s, req, outcomeCh)

	outcome := <-outcomeCh
	report := <-reportCh

	repoRoot, _ := os.Getwd()
	success := outcome.err == nil && outcome.result.Success
	lastError := ""
	if outcome.err != nil {
		lastError = outcome.err.Error()
	} else if !outcome.result.Success {
		lastError = outcome.result.Error
	}

	summary := tui.LoadWorkflowResultSummary(
		repoRoot,
		outcome.result.Task.ID,
		req.Description,
		success,
		report.lastAction,
		report.lastEvent,
		lastError,
	)
	printFallbackSummary(out, summary)

	if outcome.err != nil {
		return fmt.Errorf("run task: %w", outcome.err)
	}
	if !outcome.result.Success {
		return fmt.Errorf("task failed: %s", outcome.result.Error)
	}
	return nil
}

func consumePlainWorkflowStream(s *stream.WorkflowStream, out io.Writer) plainStreamState {
	var state plainStreamState

	for {
		select {
		case progress := <-s.Progress:
			handlePlainProgress(out, &state, progress)
		case handoff := <-s.Handoffs:
			handlePlainHandoff(out, &state, handoff)
		case logEntry := <-s.AgentLog:
			handlePlainLog(out, &state, logEntry)
		case fileUpdate := <-s.FileTree:
			handlePlainFileUpdate(out, &state, fileUpdate)
		case toast := <-s.Toast:
			handlePlainToast(out, &state, toast)
		case err := <-s.Error:
			if err != nil {
				message := "error: " + err.Error()
				fmt.Fprintf(out, "-> %s\n", message)
				state.lastEvent = message
			}
			drainPlainWorkflowStream(s, out, &state)
			return state
		case <-s.Done:
			drainPlainWorkflowStream(s, out, &state)
			return state
		}
	}
}

func drainPlainWorkflowStream(s *stream.WorkflowStream, out io.Writer, state *plainStreamState) {
	for {
		select {
		case progress := <-s.Progress:
			handlePlainProgress(out, state, progress)
		case handoff := <-s.Handoffs:
			handlePlainHandoff(out, state, handoff)
		case logEntry := <-s.AgentLog:
			handlePlainLog(out, state, logEntry)
		case fileUpdate := <-s.FileTree:
			handlePlainFileUpdate(out, state, fileUpdate)
		case toast := <-s.Toast:
			handlePlainToast(out, state, toast)
		default:
			return
		}
	}
}

func handlePlainProgress(out io.Writer, state *plainStreamState, progress stream.ProgressUpdate) {
	percent := int(progress.Percent + 0.5)
	stage := strings.TrimSpace(progress.Stage)
	message := strings.TrimSpace(progress.Message)
	if stage != state.lastStage || message != state.lastMessage || percent == 0 || percent == 100 || percent-state.lastPercent >= 20 {
		fmt.Fprintf(out, "-> [%3d%%] %s", percent, renderOrDefault(stage, "Workflow"))
		if message != "" {
			fmt.Fprintf(out, ": %s", message)
		}
		fmt.Fprintln(out)
		state.lastPercent = percent
		state.lastStage = stage
		state.lastMessage = message
		if message != "" {
			state.lastAction = message
			state.lastEvent = message
		}
	}
}

func handlePlainHandoff(out io.Writer, state *plainStreamState, handoff stream.HandoffEvent) {
	message := fmt.Sprintf("handoff %s -> %s", renderOrDefault(handoff.From, "start"), renderOrDefault(handoff.To, "done"))
	if strings.TrimSpace(handoff.Reason) != "" {
		message += " (" + strings.TrimSpace(handoff.Reason) + ")"
	}
	fmt.Fprintf(out, "-> %s\n", message)
	state.lastEvent = message
}

func handlePlainLog(out io.Writer, state *plainStreamState, logEntry stream.AgentLogEntry) {
	level := strings.ToLower(strings.TrimSpace(logEntry.Level))
	if level == "debug" {
		return
	}
	prefix := logEntry.AgentRole
	if prefix == "" {
		prefix = "workflow"
	}
	message := fmt.Sprintf("%s: %s", prefix, strings.TrimSpace(logEntry.Message))
	fmt.Fprintf(out, "-> %s\n", message)
	state.lastEvent = message
}

func handlePlainFileUpdate(out io.Writer, state *plainStreamState, fileUpdate stream.FileTreeUpdate) {
	if strings.TrimSpace(fileUpdate.Path) == "" {
		return
	}
	message := fmt.Sprintf("file %s: %s", strings.TrimSpace(fileUpdate.Action), fileUpdate.Path)
	fmt.Fprintf(out, "-> %s\n", message)
	state.lastEvent = message
}

func handlePlainToast(out io.Writer, state *plainStreamState, toast stream.ToastNotification) {
	message := strings.TrimSpace(toast.Message)
	if message == "" {
		return
	}
	fmt.Fprintf(out, "-> %s\n", message)
	state.lastEvent = message
}

func printFallbackSummary(out io.Writer, summary tui.WorkflowResultSummary) {
	statusLabel := "complete"
	if !summary.Success {
		statusLabel = "failed"
	}

	fmt.Fprintln(out)
	fmt.Fprintf(out, "[%s] %s\n", strings.ToUpper(statusLabel), renderOrDefault(summary.Description, "Task"))
	if strings.TrimSpace(summary.TaskID) != "" {
		fmt.Fprintf(out, "Task ID: %s\n", summary.TaskID)
	}
	fmt.Fprintf(out, "Status: %s\n", renderOrDefault(summary.Status, "unknown"))
	fmt.Fprintf(out, "Sandbox: %s\n", renderOrDefault(summary.Sandbox, "unknown"))
	if len(summary.Capabilities) > 0 {
		fmt.Fprintf(out, "Capabilities: %s\n", strings.Join(summary.Capabilities, ", "))
	} else {
		fmt.Fprintln(out, "Capabilities: none")
	}
	if strings.TrimSpace(summary.SummaryPath) != "" {
		fmt.Fprintf(out, "Summary: %s\n", summary.SummaryPath)
	}
	if strings.TrimSpace(summary.PrimaryArtifact) != "" {
		fmt.Fprintf(out, "Main artifact: %s\n", summary.PrimaryArtifact)
	}
	if len(summary.Artifacts) > 0 {
		fmt.Fprintln(out, "Artifacts:")
		for _, artifact := range summary.Artifacts {
			if strings.TrimSpace(artifact.Path) == "" {
				continue
			}
			fmt.Fprintf(out, "  - %s: %s\n", renderOrDefault(artifact.Label, "artifact"), artifact.Path)
		}
	}
	if text := strings.TrimSpace(summary.SummaryText); text != "" {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Summary")
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				fmt.Fprintln(out)
				continue
			}
			fmt.Fprintf(out, "  %s\n", line)
		}
	}
}

func renderOrDefault(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
