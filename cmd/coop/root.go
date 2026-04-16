package main

import "github.com/spf13/cobra"

func newRootCmd() *cobra.Command {
	resetCLIState()

	rootCmd := &cobra.Command{
		Use:           "coop",
		Short:         "Cooperations - local-first configurable flow runner",
		Long:          "Runs inspectable local workflows through declarative flows, execution profiles, and project policies.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	runCmd := &cobra.Command{
		Use:   "run [task]",
		Short: "Execute a task through a selected flow",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runTask,
	}
	addSharedTaskFlags(runCmd)
	runCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show detailed output")
	runCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview the resolved flow/profile/policy without executing")
	runCmd.Flags().IntVar(&maxCycles, "max-cycles", 0, "Override max review cycles")
	runCmd.Flags().StringVarP(&outputFile, "output", "o", "", "Write generated code to a file")

	statusCmd := &cobra.Command{
		Use:   "status [task_id]",
		Short: "Show task status",
		Args:  cobra.MaximumNArgs(1),
		RunE:  showStatus,
	}

	historyCmd := &cobra.Command{
		Use:   "history",
		Short: "List past tasks",
		RunE:  showHistory,
	}
	var historyLimit int
	historyCmd.Flags().IntVar(&historyLimit, "limit", 10, "Number of tasks to show")

	guiCmd := &cobra.Command{
		Use:   "gui [task]",
		Short: "Launch the graphical interface for a flow run",
		Long:  "Opens the exploratory Gio-based GUI for interactive flow execution and review.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runGUI,
	}
	var guiDemoMode bool
	guiCmd.Flags().BoolVar(&guiDemoMode, "demo", false, "Run in demo mode with stub progress")
	addSharedTaskFlags(guiCmd)

	tuiCmd := &cobra.Command{
		Use:   "tui [task]",
		Short: "Launch the terminal interface for a flow run",
		Long:  "Opens the Bubble Tea-based TUI for interactive flow execution.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runTUI,
	}
	var tuiDemoMode bool
	tuiCmd.Flags().BoolVar(&tuiDemoMode, "demo", false, "Run in demo mode with simulated workflow")
	addSharedTaskFlags(tuiCmd)

	rootCmd.AddCommand(runCmd, statusCmd, historyCmd, guiCmd, tuiCmd, newFlowsCmd())
	return rootCmd
}

func addSharedTaskFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&workflowType, "workflow", "", "Select flow preset or flow YAML path")
	cmd.Flags().StringVar(&profileName, "profile", "", "Select execution profile or profile YAML path")
	cmd.Flags().StringVar(&policyName, "policy", "", "Select project policy or project-policy YAML path")
	cmd.Flags().StringVar(&taskFile, "task-file", "", "Load task input from a JSON or YAML file")
	cmd.Flags().StringVar(&sandboxMode, "sandbox", "", "Sandbox mode for the task: read-only, workspace-write, danger-full-access")
	cmd.Flags().StringArrayVar(&capabilities, "capability", nil, "Task capability reference (repeatable): plugin:<name>, plugin_skill:<plugin>:<skill>, skill:<name>")
}

func resetCLIState() {
	verbose = false
	dryRun = false
	maxCycles = 0
	workflowType = ""
	profileName = ""
	policyName = ""
	outputFile = ""
	taskFile = ""
	sandboxMode = ""
	capabilities = nil
}
