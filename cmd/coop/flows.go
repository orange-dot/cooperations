package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cooperations/internal/orchestrator"
	"cooperations/internal/types"

	"github.com/spf13/cobra"
	yaml "go.yaml.in/yaml/v3"
)

func newFlowsCmd() *cobra.Command {
	flowsCmd := &cobra.Command{
		Use:   "flows",
		Short: "Inspect, validate, and prepare configurable flows",
	}

	var listJSON bool
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List built-in flows, profiles, and detected local overrides",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("resolve repo root: %w", err)
			}
			catalog, err := orchestrator.DiscoverConfigCatalog(repoRoot)
			if err != nil {
				return err
			}
			if listJSON {
				return writeJSON(cmd.OutOrStdout(), catalog)
			}
			printCatalog(cmd.OutOrStdout(), repoRoot, catalog)
			return nil
		},
	}
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Render the catalog as JSON")

	var showJSON bool
	var showProfile string
	var showPolicy string
	showCmd := &cobra.Command{
		Use:   "show [flow-id]",
		Short: "Show a resolved flow, profile, or project policy",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("resolve repo root: %w", err)
			}

			switch {
			case strings.TrimSpace(showProfile) != "" && strings.TrimSpace(showPolicy) != "":
				return fmt.Errorf("choose only one of --profile or --policy")
			case strings.TrimSpace(showProfile) != "":
				profile, err := orchestrator.DescribeExecutionProfile(repoRoot, showProfile)
				if err != nil {
					return err
				}
				if showJSON {
					return writeJSON(cmd.OutOrStdout(), profile)
				}
				printProfile(cmd.OutOrStdout(), repoRoot, profile)
				return nil
			case strings.TrimSpace(showPolicy) != "":
				policy, err := orchestrator.DescribeProjectPolicy(repoRoot, showPolicy)
				if err != nil {
					return err
				}
				if showJSON {
					return writeJSON(cmd.OutOrStdout(), policy)
				}
				printPolicy(cmd.OutOrStdout(), repoRoot, policy)
				return nil
			default:
				if len(args) != 1 {
					return fmt.Errorf("flow id is required unless --profile or --policy is used")
				}
				flow, err := orchestrator.DescribeFlow(repoRoot, args[0])
				if err != nil {
					return err
				}
				template, err := orchestrator.GenerateTaskTemplate(repoRoot, orchestrator.TaskTemplateOptions{Flow: flow.ID})
				if err != nil {
					return err
				}
				if showJSON {
					return writeJSON(cmd.OutOrStdout(), map[string]any{
						"flow":            flow,
						"default_profile": template.Profile,
						"default_policy":  template.Policy,
						"example_task":    template,
					})
				}
				printFlow(cmd.OutOrStdout(), repoRoot, flow, template)
				return nil
			}
		},
	}
	showCmd.Flags().BoolVar(&showJSON, "json", false, "Render the resolved definition as JSON")
	showCmd.Flags().StringVar(&showProfile, "profile", "", "Show an execution profile instead of a flow")
	showCmd.Flags().StringVar(&showPolicy, "policy", "", "Show a project policy instead of a flow")

	var validateFlow string
	var validateProfile string
	var validatePolicy string
	var validateTaskFile string
	var validateSandbox string
	var validateCapabilities []string
	var validateJSON bool
	var validateProbe bool
	validateCmd := &cobra.Command{
		Use:   "validate [task-description]",
		Short: "Validate a flow/profile/policy selection and current runtime readiness",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("resolve repo root: %w", err)
			}

			req, err := buildFlowTaskRequest(flowTaskOptions{
				description:  firstArg(args),
				flow:         validateFlow,
				profile:      validateProfile,
				policy:       validatePolicy,
				taskFile:     validateTaskFile,
				sandbox:      validateSandbox,
				capabilities: validateCapabilities,
			})
			if err != nil {
				return err
			}

			report, err := orchestrator.ValidateTaskConfiguration(repoRoot, req, orchestrator.ValidationOptions{Probe: validateProbe})
			if err != nil {
				return err
			}
			if validateJSON {
				if err := writeJSON(cmd.OutOrStdout(), report); err != nil {
					return err
				}
			} else {
				printValidationReport(cmd.OutOrStdout(), repoRoot, report, validateProbe)
			}
			if report.Overall == orchestrator.ValidationFail {
				return errors.New("validation failed")
			}
			return nil
		},
	}
	validateCmd.Flags().StringVar(&validateFlow, "workflow", "", "Select flow preset or flow YAML path")
	validateCmd.Flags().StringVar(&validateProfile, "profile", "", "Select execution profile or profile YAML path")
	validateCmd.Flags().StringVar(&validatePolicy, "policy", "", "Select project policy or project-policy YAML path")
	validateCmd.Flags().StringVar(&validateTaskFile, "task-file", "", "Load task input from a JSON or YAML file")
	validateCmd.Flags().StringVar(&validateSandbox, "sandbox", "", "Override sandbox during validation")
	validateCmd.Flags().StringArrayVar(&validateCapabilities, "capability", nil, "Task capability reference (repeatable)")
	validateCmd.Flags().BoolVar(&validateJSON, "json", false, "Render the validation report as JSON")
	validateCmd.Flags().BoolVar(&validateProbe, "probe", false, "Run deeper local executor probes in addition to config validation")

	var generateFlow string
	var generateProfile string
	var generatePolicy string
	var generateDescription string
	var generateSeedApproval string
	var generateApprovalNote string
	var generateOutput string
	generateCmd := &cobra.Command{
		Use:   "generate-task",
		Short: "Generate a starter YAML task file for a flow",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("resolve repo root: %w", err)
			}

			template, err := orchestrator.GenerateTaskTemplate(repoRoot, orchestrator.TaskTemplateOptions{
				Flow:         generateFlow,
				Profile:      generateProfile,
				Policy:       generatePolicy,
				Description:  generateDescription,
				SeedApproval: generateSeedApproval,
				ApprovalNote: generateApprovalNote,
			})
			if err != nil {
				return err
			}

			data, err := yaml.Marshal(template)
			if err != nil {
				return fmt.Errorf("marshal task template: %w", err)
			}

			if strings.TrimSpace(generateOutput) != "" {
				if err := os.WriteFile(generateOutput, data, 0644); err != nil {
					return fmt.Errorf("write task template: %w", err)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Wrote task template to %s\n", generateOutput)
				return nil
			}

			_, err = cmd.OutOrStdout().Write(data)
			return err
		},
	}
	generateCmd.Flags().StringVar(&generateFlow, "workflow", "software_patch", "Select flow preset or flow YAML path")
	generateCmd.Flags().StringVar(&generateProfile, "profile", "", "Select execution profile or profile YAML path")
	generateCmd.Flags().StringVar(&generatePolicy, "policy", "", "Select project policy or project-policy YAML path")
	generateCmd.Flags().StringVar(&generateDescription, "description", "", "Override the template task description")
	generateCmd.Flags().StringVar(&generateSeedApproval, "seed-approval", "", "Seed all approval states with one decision: approve, return-to-step, or reject")
	generateCmd.Flags().StringVar(&generateApprovalNote, "approval-note", "", "Optional note attached to seeded approval decisions")
	generateCmd.Flags().StringVarP(&generateOutput, "output", "o", "", "Write the generated YAML to a file instead of stdout")

	flowsCmd.AddCommand(listCmd, showCmd, validateCmd, generateCmd)
	return flowsCmd
}

type flowTaskOptions struct {
	description  string
	flow         string
	profile      string
	policy       string
	taskFile     string
	sandbox      string
	capabilities []string
}

func buildFlowTaskRequest(opts flowTaskOptions) (types.TaskRequest, error) {
	var req types.TaskRequest
	var err error

	if strings.TrimSpace(opts.taskFile) != "" {
		req, err = orchestrator.LoadTaskRequestFile(opts.taskFile)
		if err != nil {
			return types.TaskRequest{}, err
		}
	}
	if strings.TrimSpace(opts.description) != "" {
		req.Description = opts.description
	}
	if strings.TrimSpace(opts.flow) != "" {
		req.Flow = opts.flow
	}
	if strings.TrimSpace(opts.profile) != "" {
		req.Profile = opts.profile
	}
	if strings.TrimSpace(opts.policy) != "" {
		req.Policy = opts.policy
	}
	if strings.TrimSpace(opts.sandbox) != "" {
		req.Sandbox = types.SandboxMode(opts.sandbox)
	}
	if len(opts.capabilities) > 0 {
		req.Capabilities = append([]string(nil), opts.capabilities...)
	}
	return orchestrator.NormalizeTaskRequest(req)
}

func printCatalog(out io.Writer, repoRoot string, catalog orchestrator.ConfigCatalog) {
	printCatalogSection(out, repoRoot, "Flows", catalog.Flows)
	printCatalogSection(out, repoRoot, "Execution Profiles", catalog.Profiles)
	printCatalogSection(out, repoRoot, "Project Policies", catalog.Policies)
}

func printCatalogSection(out io.Writer, repoRoot string, title string, entries []orchestrator.ConfigCatalogEntry) {
	fmt.Fprintf(out, "%s\n", title)
	if len(entries) == 0 {
		fmt.Fprintln(out, "  (none)")
		fmt.Fprintln(out)
		return
	}
	for _, entry := range entries {
		line := fmt.Sprintf("  - %s", entry.ID)
		if strings.TrimSpace(entry.Name) != "" {
			line += ": " + entry.Name
		}
		line += fmt.Sprintf(" [%s]", entry.Source)
		if entry.OverridesBuiltin {
			line += " overrides built-in"
		}
		if strings.TrimSpace(entry.Error) != "" {
			line += " INVALID"
		}
		fmt.Fprintln(out, line)
		fmt.Fprintf(out, "    %s\n", displayPath(repoRoot, entry.Path))
		if strings.TrimSpace(entry.Error) != "" {
			fmt.Fprintf(out, "    error: %s\n", entry.Error)
		}
	}
	fmt.Fprintln(out)
}

func printFlow(out io.Writer, repoRoot string, flow orchestrator.ResolvedFlowDefinition, example types.TaskRequest) {
	fmt.Fprintf(out, "Flow: %s\n", flow.ID)
	if strings.TrimSpace(flow.Flow.Name) != "" {
		fmt.Fprintf(out, "Name: %s\n", flow.Flow.Name)
	}
	fmt.Fprintf(out, "Source: %s\n", flow.Source)
	fmt.Fprintf(out, "Path: %s\n", displayPath(repoRoot, flow.Path))
	fmt.Fprintf(out, "Start state: %s\n", flow.Flow.StartAt)
	fmt.Fprintf(out, "Suggested profile: %s\n", example.Profile)
	fmt.Fprintf(out, "Suggested policy: %s\n", example.Policy)
	fmt.Fprintln(out, "States:")

	stateIDs := make([]string, 0, len(flow.Flow.States))
	for stateID := range flow.Flow.States {
		stateIDs = append(stateIDs, stateID)
	}
	sortStrings(stateIDs)
	for _, stateID := range stateIDs {
		state := flow.Flow.States[stateID]
		line := fmt.Sprintf("  - %s: %s", stateID, state.Type)
		if strings.TrimSpace(state.Role) != "" {
			line += " role=" + state.Role
		}
		if strings.TrimSpace(state.Next) != "" {
			line += " next=" + state.Next
		}
		if state.Type == orchestrator.FlowStateApproval && strings.TrimSpace(state.ReturnTo) != "" {
			line += " return_to=" + state.ReturnTo
		}
		fmt.Fprintln(out, line)
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Example")
	fmt.Fprintf(out, "  coop run --workflow %s --profile %s --policy %s --sandbox %s %q\n", flow.ID, example.Profile, example.Policy, example.Sandbox, example.Description)
}

func printProfile(out io.Writer, repoRoot string, profile orchestrator.ResolvedExecutionProfile) {
	fmt.Fprintf(out, "Execution Profile: %s\n", profile.ID)
	if strings.TrimSpace(profile.Profile.Name) != "" {
		fmt.Fprintf(out, "Name: %s\n", profile.Profile.Name)
	}
	fmt.Fprintf(out, "Source: %s\n", profile.Source)
	fmt.Fprintf(out, "Path: %s\n", displayPath(repoRoot, profile.Path))
	fmt.Fprintf(out, "Sandbox: %s\n", profile.Profile.Sandbox)
	if len(profile.Profile.Capabilities) > 0 {
		fmt.Fprintf(out, "Capabilities: %s\n", strings.Join(profile.Profile.Capabilities, ", "))
	} else {
		fmt.Fprintln(out, "Capabilities: none")
	}
	fmt.Fprintf(out, "Max review cycles: %d\n", profile.Profile.Defaults.MaxReviewCycles)
	if strings.TrimSpace(profile.Profile.Defaults.Timeout) != "" {
		fmt.Fprintf(out, "Timeout: %s\n", profile.Profile.Defaults.Timeout)
	}
	fmt.Fprintf(out, "Allow parallel: %t\n", profile.Profile.Policy.AllowParallel)
	fmt.Fprintf(out, "Allow MCP steps: %t\n", profile.Profile.Policy.AllowMCPSteps)
	fmt.Fprintf(out, "Allow shell steps: %t\n", profile.Profile.Policy.AllowShellSteps)
	fmt.Fprintf(out, "Allow privileged shell: %t\n", profile.Profile.Policy.AllowPrivilegedShell)
}

func printPolicy(out io.Writer, repoRoot string, policy orchestrator.ResolvedProjectPolicy) {
	fmt.Fprintf(out, "Project Policy: %s\n", policy.ID)
	fmt.Fprintf(out, "Source: %s\n", policy.Source)
	fmt.Fprintf(out, "Path: %s\n", displayPath(repoRoot, policy.Path))
	fmt.Fprintf(out, "Allow privileged shell: %t\n", policy.Policy.Policy.AllowPrivilegedShell)
	fmt.Fprintf(out, "Require explicit choice when default missing: %t\n", policy.Policy.Policy.RequireExplicitChoiceWhenDefaultMissing)
	fmt.Fprintln(out, "Roles:")

	roleNames := make([]string, 0, len(policy.Policy.Roles))
	for role := range policy.Policy.Roles {
		roleNames = append(roleNames, role)
	}
	sortStrings(roleNames)
	for _, role := range roleNames {
		rolePolicy := policy.Policy.Roles[role]
		line := fmt.Sprintf("  - %s", role)
		if rolePolicy.ManualOnly {
			line += " manual-only"
		} else {
			line += fmt.Sprintf(" default=%s/%s", rolePolicy.DefaultAssignment.Provider, rolePolicy.DefaultAssignment.Model)
		}
		fmt.Fprintln(out, line)
	}
}

func printValidationReport(out io.Writer, repoRoot string, report orchestrator.ValidationReport, probe bool) {
	fmt.Fprintf(out, "Validation: %s\n", strings.ToUpper(string(report.Overall)))
	fmt.Fprintf(out, "Flow: %s\n", report.Preview.Flow.ID)
	fmt.Fprintf(out, "Profile: %s\n", report.Preview.Profile.ID)
	fmt.Fprintf(out, "Policy: %s\n", report.Preview.Policy.ID)
	fmt.Fprintf(out, "Sandbox: %s\n", report.Preview.EffectiveRequest.Sandbox)
	if probe {
		fmt.Fprintln(out, "Probe mode: enabled")
	}
	fmt.Fprintf(out, "Start state: %s (%s)\n", report.Preview.StartState, report.Preview.StartRole)
	if len(report.Preview.StateTypes) > 0 {
		typesList := make([]string, 0, len(report.Preview.StateTypes))
		for _, stateType := range report.Preview.StateTypes {
			typesList = append(typesList, string(stateType))
		}
		fmt.Fprintf(out, "State types: %s\n", strings.Join(typesList, ", "))
	}
	fmt.Fprintln(out)
	for _, check := range report.Checks {
		fmt.Fprintf(out, "- [%s] %s: %s\n", strings.ToUpper(string(check.Status)), check.Name, check.Summary)
		if strings.TrimSpace(check.Detail) != "" {
			fmt.Fprintf(out, "  %s\n", strings.TrimSpace(check.Detail))
		}
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Resolved flow path: %s\n", displayPath(repoRoot, report.Preview.Flow.Path))
	fmt.Fprintf(out, "Resolved profile path: %s\n", displayPath(repoRoot, report.Preview.Profile.Path))
	fmt.Fprintf(out, "Resolved policy path: %s\n", displayPath(repoRoot, report.Preview.Policy.Path))
}

func writeJSON(out io.Writer, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(append(data, '\n'))
	return err
}

func displayPath(repoRoot string, path string) string {
	if strings.HasPrefix(path, "builtins/") {
		return path
	}
	if rel, err := filepath.Rel(repoRoot, path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}

func sortStrings(values []string) {
	slices.Sort(values)
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}
