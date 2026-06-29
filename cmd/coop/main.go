// Package main provides the CLI entry point for the cooperations orchestrator.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"cooperations/internal/gui"
	"cooperations/internal/logging"
	"cooperations/internal/orchestrator"
	"cooperations/internal/tui"
	"cooperations/internal/tui/demo"
	"cooperations/internal/tui/stream"
	"cooperations/internal/types"
	"cooperations/pkg/coopstep"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

var (
	verbose      bool
	dryRun       bool
	maxCycles    int
	workflowType string
	profileName  string
	policyName   string
	outputFile   string
	taskFile     string
	sandboxMode  string
	capabilities []string
	stepDecision string
	stepNote     string
	stepReturnTo string
)

func main() {
	// Load .env file if present
	_ = godotenv.Load()

	// Setup logging
	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}
	logging.Setup(logLevel)

	// Root command
	rootCmd := &cobra.Command{
		Use:   "coop",
		Short: "Cooperations - local-first AI workflow orchestration toolkit",
		Long:  "Coordinates specialized CLI-backed agents for local software workflow orchestration.",
	}

	// Run command
	runCmd := &cobra.Command{
		Use:   "run [task]",
		Short: "Execute a task through the mob programming workflow",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runTask,
	}
	runCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show detailed output")
	runCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show routing decision without executing")
	runCmd.Flags().IntVar(&maxCycles, "max-cycles", 0, "Override max review cycles")
	runCmd.Flags().StringVar(&workflowType, "workflow", "", "Select flow preset or flow YAML path")
	runCmd.Flags().StringVar(&profileName, "profile", "", "Select execution profile or profile YAML path")
	runCmd.Flags().StringVar(&policyName, "policy", "", "Select project policy or policy YAML path")
	runCmd.Flags().StringVarP(&outputFile, "output", "o", "", "Write generated code to file")
	runCmd.Flags().StringVar(&taskFile, "task-file", "", "Load task input from a JSON or YAML file")
	runCmd.Flags().StringVar(&sandboxMode, "sandbox", "", "Sandbox mode for the task: read-only, workspace-write, danger-full-access")
	runCmd.Flags().StringArrayVar(&capabilities, "capability", nil, "Task capability reference (repeatable): plugin:<name>, plugin_skill:<plugin>:<skill>, skill:<name>")

	// Status command
	statusCmd := &cobra.Command{
		Use:   "status [task_id]",
		Short: "Show task status",
		Args:  cobra.MaximumNArgs(1),
		RunE:  showStatus,
	}

	// History command
	historyCmd := &cobra.Command{
		Use:   "history",
		Short: "List past tasks",
		RunE:  showHistory,
	}
	var historyLimit int
	historyCmd.Flags().IntVar(&historyLimit, "limit", 10, "Number of tasks to show")

	// GUI command
	guiCmd := &cobra.Command{
		Use:   "gui [task]",
		Short: "Launch the graphical interface for a task",
		Long:  "Opens the exploratory Gio-based GUI for interactive workflow playback and review.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runGUI,
	}
	var guiDemoMode bool
	guiCmd.Flags().BoolVar(&guiDemoMode, "demo", false, "Run in demo mode with stub progress")
	guiCmd.Flags().StringVar(&taskFile, "task-file", "", "Load task input from a JSON or YAML file")
	guiCmd.Flags().StringVar(&workflowType, "workflow", "", "Select flow preset or flow YAML path")
	guiCmd.Flags().StringVar(&profileName, "profile", "", "Select execution profile or profile YAML path")
	guiCmd.Flags().StringVar(&policyName, "policy", "", "Select project policy or policy YAML path")
	guiCmd.Flags().StringVar(&sandboxMode, "sandbox", "", "Sandbox mode for the task: read-only, workspace-write, danger-full-access")
	guiCmd.Flags().StringArrayVar(&capabilities, "capability", nil, "Task capability reference (repeatable): plugin:<name>, plugin_skill:<plugin>:<skill>, skill:<name>")

	// TUI command
	tuiCmd := &cobra.Command{
		Use:   "tui [task]",
		Short: "Launch the terminal user interface",
		Long:  "Opens the Bubble Tea-based TUI for interactive workflow execution.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runTUI,
	}
	var tuiDemoMode bool
	tuiCmd.Flags().BoolVar(&tuiDemoMode, "demo", false, "Run in demo mode with simulated workflow")
	tuiCmd.Flags().StringVar(&taskFile, "task-file", "", "Load task input from a JSON or YAML file")
	tuiCmd.Flags().StringVar(&workflowType, "workflow", "", "Select flow preset or flow YAML path")
	tuiCmd.Flags().StringVar(&profileName, "profile", "", "Select execution profile or profile YAML path")
	tuiCmd.Flags().StringVar(&policyName, "policy", "", "Select project policy or policy YAML path")
	tuiCmd.Flags().StringVar(&sandboxMode, "sandbox", "", "Sandbox mode for the task: read-only, workspace-write, danger-full-access")
	tuiCmd.Flags().StringArrayVar(&capabilities, "capability", nil, "Task capability reference (repeatable): plugin:<name>, plugin_skill:<plugin>:<skill>, skill:<name>")

	rootCmd.AddCommand(runCmd, statusCmd, historyCmd, guiCmd, tuiCmd)

	stepCmd := &cobra.Command{
		Use:   "step",
		Short: "Run Cooperations through the durable n8n step/resume surface",
	}
	stepStartCmd := &cobra.Command{
		Use:   "start [task]",
		Short: "Start a stepper task and run until approval, completion, or failure",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runStepStart,
	}
	stepStartCmd.Flags().StringVar(&taskFile, "task-file", "", "Load task input from a JSON or YAML file")
	stepStartCmd.Flags().StringVar(&workflowType, "workflow", "", "Select flow preset or flow YAML path")
	stepStartCmd.Flags().StringVar(&profileName, "profile", "", "Select execution profile or profile YAML path")
	stepStartCmd.Flags().StringVar(&policyName, "policy", "", "Select project policy or policy YAML path")
	stepStartCmd.Flags().StringVar(&sandboxMode, "sandbox", "", "Sandbox mode for the task: read-only or workspace-write")
	stepStartCmd.Flags().StringArrayVar(&capabilities, "capability", nil, "Task capability reference (repeatable)")

	stepResumeCmd := &cobra.Command{
		Use:   "resume <task_id>",
		Short: "Resume a task paused at an approval state",
		Args:  cobra.ExactArgs(1),
		RunE:  runStepResume,
	}
	stepResumeCmd.Flags().StringVar(&stepDecision, "decision", "", "Approval decision: approve, edit, return-to-step, or reject")
	stepResumeCmd.Flags().StringVar(&stepNote, "note", "", "Approval note")
	stepResumeCmd.Flags().StringVar(&stepReturnTo, "return-to", "", "Override return target for edit/return-to-step")

	stepStatusCmd := &cobra.Command{
		Use:   "status <task_id>",
		Short: "Show durable stepper status",
		Args:  cobra.ExactArgs(1),
		RunE:  runStepStatus,
	}
	stepCmd.AddCommand(stepStartCmd, stepResumeCmd, stepStatusCmd)
	rootCmd.AddCommand(stepCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runTask(cmd *cobra.Command, args []string) error {
	req, err := buildTaskRequest(cmd, args)
	if err != nil {
		return err
	}

	// Get max cycles from env or flag
	config := orchestrator.WorkflowConfig{
		MaxReviewCycles: currentMaxCycles(),
	}

	orch, err := orchestrator.New(config)
	if err != nil {
		return fmt.Errorf("initialize orchestrator: %w", err)
	}

	// Dry run mode
	if dryRun {
		role, confidence := orch.DryRun(req.Description)
		fmt.Printf("[DRY-RUN] Task would be routed to: %s (confidence: %.0f%%)\n", role, confidence*100)
		return nil
	}

	// Setup context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle interrupt signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nInterrupted, cancelling...")
		cancel()
	}()

	// Run the task
	fmt.Printf("[START] Running task: %s\n", truncate(req.Description, 60))
	result, err := orch.RunTask(ctx, req)
	if err != nil {
		return fmt.Errorf("run task: %w", err)
	}

	// Print result
	if result.Success {
		fmt.Printf("[COMPLETE] Task %s completed successfully\n", result.Task.ID)
	} else {
		fmt.Printf("[FAILED] Task %s failed: %s\n", result.Task.ID, result.Error)
	}

	fmt.Printf("Artifacts saved to: .cooperations/handoffs/%s.json\n", result.Task.ID)

	// Write code to output file if specified
	if outputFile != "" && result.Artifacts.Code != "" {
		code := extractCode(result.Artifacts.Code)
		if err := os.WriteFile(outputFile, []byte(code), 0644); err != nil {
			return fmt.Errorf("write output file: %w", err)
		}
		fmt.Printf("Code written to: %s\n", outputFile)
	}

	if verbose && result.Artifacts.Code != "" {
		fmt.Println("\n--- Generated Code ---")
		fmt.Println(result.Artifacts.Code)
	}

	return nil
}

// extractCode extracts code from markdown code blocks if present.
func extractCode(content string) string {
	// Check if content is wrapped in markdown code block
	if len(content) > 6 && content[:3] == "```" {
		// Find the end of the first line (language identifier)
		start := 3
		for start < len(content) && content[start] != '\n' {
			start++
		}
		if start < len(content) {
			start++ // skip the newline
		}

		// Find the closing ```
		end := len(content) - 1
		for end > start && content[end] != '`' {
			end--
		}
		// Move back to before the closing ```
		if end > start+2 && content[end-1] == '`' && content[end-2] == '`' {
			end -= 2
		}
		// Trim trailing newline before ```
		for end > start && (content[end-1] == '\n' || content[end-1] == '\r') {
			end--
		}

		if end > start {
			return content[start:end]
		}
	}
	return content
}

func showStatus(cmd *cobra.Command, args []string) error {
	config := orchestrator.DefaultWorkflowConfig()
	orch, err := orchestrator.New(config)
	if err != nil {
		return fmt.Errorf("initialize orchestrator: %w", err)
	}

	if len(args) == 0 {
		// Show most recent task
		tasks, err := orch.ListTasks()
		if err != nil {
			return err
		}
		if len(tasks) == 0 {
			fmt.Println("No tasks found")
			return nil
		}
		task := tasks[len(tasks)-1]
		printTaskInfo(task)
		return nil
	}

	// Show specific task
	task, err := orch.GetTask(args[0])
	if err != nil {
		return err
	}
	printTaskInfo(*task)

	// Show handoffs
	handoffs, err := orch.GetHandoffs(args[0])
	if err != nil {
		return err
	}
	if len(handoffs) > 0 {
		fmt.Printf("\nHandoffs: %d\n", len(handoffs))
		for i, h := range handoffs {
			modelName := h.Metadata.ModelName
			if modelName == "" {
				modelName = h.Metadata.Model
			}
			fmt.Printf("  %d. %s -> %s (%s", i+1, h.FromRole, h.ToRole, modelName)
			if h.Metadata.ModelEffort != "" {
				fmt.Printf(", effort=%s", h.Metadata.ModelEffort)
			}
			if h.Metadata.Sandbox != "" {
				fmt.Printf(", sandbox=%s", h.Metadata.Sandbox)
			}
			fmt.Printf(", %d tokens)\n", h.Metadata.TokensUsed)
		}
	}

	return nil
}

func showHistory(cmd *cobra.Command, args []string) error {
	config := orchestrator.DefaultWorkflowConfig()
	orch, err := orchestrator.New(config)
	if err != nil {
		return fmt.Errorf("initialize orchestrator: %w", err)
	}

	tasks, err := orch.ListTasks()
	if err != nil {
		return err
	}

	if len(tasks) == 0 {
		fmt.Println("No tasks found")
		return nil
	}

	limit, _ := cmd.Flags().GetInt("limit")
	start := 0
	if len(tasks) > limit {
		start = len(tasks) - limit
	}

	fmt.Printf("Recent tasks (showing %d of %d):\n\n", min(limit, len(tasks)), len(tasks))
	for i := start; i < len(tasks); i++ {
		t := tasks[i]
		fmt.Printf("  %s  [%s]  %s", t.ID, t.Status, truncate(t.Description, 50))
		if t.Flow != "" {
			fmt.Printf("  flow=%s", t.Flow)
		}
		if t.Profile != "" {
			fmt.Printf("  profile=%s", t.Profile)
		}
		if t.Policy != "" {
			fmt.Printf("  policy=%s", t.Policy)
		}
		if t.Sandbox != "" {
			fmt.Printf("  sandbox=%s", t.Sandbox)
		}
		if len(t.Capabilities) > 0 {
			fmt.Printf("  capabilities=%s", strings.Join(t.Capabilities, ","))
		}
		fmt.Println()
	}

	return nil
}

func runGUI(cmd *cobra.Command, args []string) error {
	demo, _ := cmd.Flags().GetBool("demo")
	req, err := buildTaskRequest(cmd, args)
	if err != nil {
		return err
	}

	app := gui.NewApp()
	return app.RunTaskWithDemo(req, demo)
}

func runTUI(cmd *cobra.Command, args []string) error {
	demoMode, _ := cmd.Flags().GetBool("demo")
	var req types.TaskRequest
	var err error
	taskLabel := "Demo workflow"
	if !demoMode {
		req, err = buildTaskRequest(cmd, args)
		if err != nil {
			return err
		}
		taskLabel = req.Description
	}

	if err := tui.CheckInteractiveTTY(); err != nil {
		return runTUIFallback(cmd, demoMode, req, err)
	}

	workflowStream := stream.NewWorkflowStream()
	if demoMode {
		go demo.Run(workflowStream)
	} else {
		go runTUIWorkflow(workflowStream, req, nil)
	}

	if err := tui.RunWithTask(workflowStream, taskLabel); err != nil {
		if tui.IsTTYStartupError(err) {
			return runTUIFallback(cmd, demoMode, req, err)
		}
		return err
	}
	return nil
}

func runTUIWorkflow(s *stream.WorkflowStream, req types.TaskRequest, outcomeCh chan<- workflowOutcome) {
	config := orchestrator.WorkflowConfig{
		MaxReviewCycles: currentMaxCycles(),
	}

	orch, err := orchestrator.New(config)
	if err != nil {
		outcome := workflowOutcome{err: fmt.Errorf("initialize orchestrator: %w", err)}
		s.SendError(outcome.err)
		sendWorkflowOutcome(outcomeCh, outcome)
		return
	}

	// Setup context
	ctx := context.Background()

	s.SendProgress(stream.ProgressUpdate{
		Percent: 0,
		Stage:   "Starting",
		Message: "Running task: " + req.Description,
	})

	// Run the workflow
	result, err := orch.RunTask(ctx, req)
	if err != nil {
		s.SendError(err)
		sendWorkflowOutcome(outcomeCh, workflowOutcome{result: result, err: err})
		return
	}

	if result.Success {
		s.SendToast(stream.ToastNotification{
			Level:   "success",
			Message: "Task completed successfully!",
		})
	} else {
		s.SendToast(stream.ToastNotification{
			Level:   "error",
			Message: "Task failed: " + result.Error,
		})
	}

	s.SignalDone()
	sendWorkflowOutcome(outcomeCh, workflowOutcome{result: result})
}

func printTaskInfo(task types.Task) {
	fmt.Printf("Task: %s\n", task.ID)
	fmt.Printf("Status: %s\n", task.Status)
	fmt.Printf("Created: %s\n", task.CreatedAt)
	fmt.Printf("Description: %s\n", task.Description)
	if task.Flow != "" {
		fmt.Printf("Flow: %s\n", task.Flow)
	}
	if task.Profile != "" {
		fmt.Printf("Profile: %s\n", task.Profile)
	}
	if task.Policy != "" {
		fmt.Printf("Policy: %s\n", task.Policy)
	}
	if task.Sandbox != "" {
		fmt.Printf("Sandbox: %s\n", task.Sandbox)
	}
	if len(task.Capabilities) > 0 {
		fmt.Printf("Capabilities: %s\n", strings.Join(task.Capabilities, ", "))
	}
}

func buildTaskRequest(cmd *cobra.Command, args []string) (types.TaskRequest, error) {
	var req types.TaskRequest
	var err error

	if taskFile != "" {
		req, err = orchestrator.LoadTaskRequestFile(taskFile)
		if err != nil {
			return types.TaskRequest{}, err
		}
	}

	if len(args) > 0 {
		req.Description = args[0]
	}
	if strings.TrimSpace(req.Description) == "" {
		return types.TaskRequest{}, fmt.Errorf("task description is required")
	}
	if strings.TrimSpace(workflowType) != "" {
		req.Flow = workflowType
	}
	if strings.TrimSpace(profileName) != "" {
		req.Profile = profileName
	}
	if strings.TrimSpace(policyName) != "" {
		req.Policy = policyName
	}

	if strings.TrimSpace(sandboxMode) != "" {
		req.Sandbox = types.SandboxMode(sandboxMode)
	}
	if len(capabilities) > 0 {
		req.Capabilities = append([]string(nil), capabilities...)
	}

	return orchestrator.NormalizeTaskRequest(req)
}

func runStepStart(cmd *cobra.Command, args []string) error {
	req, err := buildTaskRequest(cmd, args)
	if err != nil {
		return err
	}
	if req.Sandbox == types.SandboxDangerFullAccess {
		return fmt.Errorf("danger-full-access is not supported by coop step v1")
	}
	runtime, err := coopstep.New(currentMaxCycles())
	if err != nil {
		return fmt.Errorf("initialize stepper: %w", err)
	}
	result, err := runtime.Start(context.Background(), req)
	if err != nil {
		if result.SchemaVersion != 0 {
			return printJSON(result)
		}
		return err
	}
	return printJSON(result)
}

func runStepResume(cmd *cobra.Command, args []string) error {
	decision := types.ApprovalDecision{
		Decision: stepDecision,
		Note:     stepNote,
		ReturnTo: stepReturnTo,
	}
	runtime, err := coopstep.New(currentMaxCycles())
	if err != nil {
		return fmt.Errorf("initialize stepper: %w", err)
	}
	result, err := runtime.Resume(context.Background(), args[0], decision)
	if err != nil {
		if result.SchemaVersion != 0 {
			return printJSON(result)
		}
		return err
	}
	return printJSON(result)
}

func runStepStatus(cmd *cobra.Command, args []string) error {
	runtime, err := coopstep.New(currentMaxCycles())
	if err != nil {
		return fmt.Errorf("initialize stepper: %w", err)
	}
	result, err := runtime.Status(args[0])
	if err != nil {
		return err
	}
	return printJSON(result)
}

func printJSON(value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func currentMaxCycles() int {
	cycles := 2
	if envCycles := os.Getenv("MAX_REVIEW_CYCLES"); envCycles != "" {
		if c, err := strconv.Atoi(envCycles); err == nil {
			cycles = c
		}
	}
	if maxCycles > 0 {
		cycles = maxCycles
	}
	return cycles
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
