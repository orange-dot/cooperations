package orchestrator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cooperations/internal/agents"
	ctxpkg "cooperations/internal/context"
	"cooperations/internal/logging"
	"cooperations/internal/tui/stream"
	"cooperations/internal/types"
)

type flowExecution struct {
	bundle           executionBundle
	request          types.TaskRequest
	state            types.WorkflowState
	artifacts        types.HArtifacts
	stepCount        int
	totalTokens      int
	promptTokens     int
	completionTokens int
	workflowStart    time.Time
	maxReviewCycles  int
}

type flowStepResult struct {
	next    string
	outcome string
	payload map[string]any
}

func (o *Orchestrator) executeConfiguredWorkflow(ctx context.Context, task types.Task, req types.TaskRequest, bundle executionBundle) (types.WorkflowResult, error) {
	execState := flowExecution{
		bundle:  bundle,
		request: req,
		state: types.WorkflowState{
			Task:         task,
			Handoffs:     []types.Handoff{},
			CurrentRole:  roleForState(bundle.Flow.States[bundle.Flow.StartAt]),
			CurrentState: bundle.Flow.StartAt,
			FlowID:       bundle.Flow.ID,
			ProfileID:    bundle.Profile.ID,
			PolicyID:     bundle.Policy.ID,
			ReviewCycles: 0,
			State:        map[string]any{},
		},
		artifacts: types.HArtifacts{
			Reports: map[string]string{},
			Data:    map[string]any{},
		},
		workflowStart:   time.Now(),
		maxReviewCycles: bundle.Profile.Defaults.MaxReviewCycles,
	}
	if execState.maxReviewCycles <= 0 {
		execState.maxReviewCycles = o.config.MaxReviewCycles
	}
	if execState.maxReviewCycles <= 0 {
		execState.maxReviewCycles = 2
	}

	if err := o.persistWorkflowState(execState.state); err != nil {
		logging.Error("failed to save workflow state", err, "task_id", task.ID)
	}

	o.emitProgress("Starting", 0, fmt.Sprintf("Starting flow %s for task: %s", bundle.Flow.ID, task.ID))
	o.emitHandoff("user", string(execState.state.CurrentRole), "Initial flow state")

	startResult := o.hooks.Emit(ctx, HookEvent{
		Phase:       HookPhaseWorkflowStart,
		TaskID:      task.ID,
		CurrentRole: execState.state.CurrentRole,
		Metadata: map[string]any{
			"task":    task,
			"flow_id": bundle.Flow.ID,
		},
	})
	o.emitHookNotify(HookPhaseWorkflowStart, execState.state.CurrentRole, task.ID)
	if startResult.Kill {
		return o.abortConfiguredWorkflow(execState.state, execState.artifacts, startResult.Error)
	}

	currentID := bundle.Flow.StartAt
	for currentID != "" {
		select {
		case <-ctx.Done():
			return o.abortConfiguredWorkflow(execState.state, execState.artifacts, ctx.Err())
		default:
		}

		stateDef := bundle.Flow.States[currentID]
		execState.state.CurrentState = currentID
		execState.state.CurrentRole = roleForState(stateDef)

		result, err := o.executeFlowState(ctx, &execState, currentID, stateDef)
		if err != nil {
			return o.abortConfiguredWorkflow(execState.state, execState.artifacts, err)
		}

		if result.payload != nil {
			execState.state.State[currentID] = result.payload
		}
		if err := o.persistWorkflowState(execState.state); err != nil {
			logging.Error("failed to save workflow state", err, "task_id", task.ID, "state_id", currentID)
		}

		switch stateDef.Type {
		case FlowStateSucceed:
			return o.completeConfiguredWorkflow(execState.state, execState.artifacts)
		case FlowStateFail:
			errMsg := stateDef.Message
			if strings.TrimSpace(errMsg) == "" {
				errMsg = "flow reached fail state"
			}
			return o.abortConfiguredWorkflow(execState.state, execState.artifacts, errors.New(errMsg))
		}

		currentID = result.next
	}

	return o.completeConfiguredWorkflow(execState.state, execState.artifacts)
}

func (o *Orchestrator) executeFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	attempts := 1
	if stateDef.Retry != nil && stateDef.Retry.MaxAttempts > 1 {
		attempts = stateDef.Retry.MaxAttempts
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		result, err := o.executeFlowStateOnce(ctx, execState, stateID, stateDef)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if attempt < attempts {
			backoff := parseRetryBackoff(stateDef.Retry)
			if backoff > 0 {
				select {
				case <-ctx.Done():
					return flowStepResult{}, ctx.Err()
				case <-time.After(backoff):
				}
			}
		}
	}
	for _, rule := range stateDef.Catch {
		if rule.Contains == "" || strings.Contains(strings.ToLower(lastErr.Error()), strings.ToLower(rule.Contains)) {
			payload := map[string]any{
				"error":   lastErr.Error(),
				"outcome": "caught_error",
			}
			return flowStepResult{next: rule.Next, outcome: "caught_error", payload: payload}, nil
		}
	}
	return flowStepResult{}, lastErr
}

func (o *Orchestrator) executeFlowStateOnce(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	switch stateDef.Type {
	case FlowStateAgent:
		return o.executeAgentFlowState(ctx, execState, stateID, stateDef)
	case FlowStateShell:
		return o.executeShellFlowState(ctx, execState, stateID, stateDef)
	case FlowStateMCP:
		return o.executeMCPFlowState(ctx, execState, stateID, stateDef)
	case FlowStateApproval:
		return o.executeApprovalFlowState(ctx, execState, stateID, stateDef)
	case FlowStateChoice:
		return o.executeChoiceFlowState(execState, stateID, stateDef)
	case FlowStateWait:
		return o.executeWaitFlowState(ctx, stateDef)
	case FlowStateParallel:
		return o.executeParallelFlowState(ctx, execState, stateID, stateDef)
	case FlowStateCompensation:
		return o.executeCompensationFlowState(ctx, execState, stateID, stateDef)
	case FlowStateReport:
		return o.executeReportFlowState(execState, stateID, stateDef)
	case FlowStateArtifact:
		return o.executeArtifactFlowState(execState, stateID, stateDef)
	case FlowStateSucceed:
		return flowStepResult{outcome: "succeeded", payload: map[string]any{"outcome": "succeeded"}}, nil
	case FlowStateFail:
		return flowStepResult{outcome: "failed", payload: map[string]any{"outcome": "failed"}}, nil
	default:
		return flowStepResult{}, fmt.Errorf("unsupported flow state type %q", stateDef.Type)
	}
}

func (o *Orchestrator) executeAgentFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	role, err := parseRole(stateDef.Role)
	if err != nil {
		return flowStepResult{}, err
	}
	agent, ok := o.agents[role]
	if !ok {
		return flowStepResult{}, fmt.Errorf("no agent configured for role %s", role)
	}

	handoffCtx := types.HContext{
		TaskDescription: o.taskDescriptionForState(execState, stateDef),
		Requirements:    []string{},
		Constraints:     []string{},
		FilesInScope:    []string{},
		Sandbox:         execState.state.Task.Sandbox,
		Capabilities:    append([]string(nil), execState.state.Task.Capabilities...),
	}
	handoff := ctxpkg.NewHandoff(execState.state.Task.ID, role, role, handoffCtx, execState.artifacts, types.HMetadata{})

	preResult := o.hooks.Emit(ctx, HookEvent{
		Phase:       HookPhasePreAgent,
		TaskID:      execState.state.Task.ID,
		CurrentRole: role,
		Handoff:     handoff,
	})
	o.emitHookNotify(HookPhasePreAgent, role, execState.state.Task.ID)
	if preResult.Kill {
		return flowStepResult{}, preResult.Error
	}
	if preResult.Skip {
		payload := map[string]any{"outcome": "skipped"}
		return flowStepResult{
			next:    resolveOutcomeTarget(stateDef, "skipped"),
			outcome: "skipped",
			payload: payload,
		}, nil
	}
	if preResult.ModifiedHandoff != nil {
		handoff = preResult.ModifiedHandoff
	}

	logging.AgentStart(string(role), execState.state.Task.ID)
	execState.stepCount++
	roleLabel := roleToLabel(role)
	o.emitThinking(string(role), "analyzing")
	o.emitProgress(roleLabel, float64(execState.stepCount*100)/float64(maxInt(1, len(execState.bundle.Flow.States))), fmt.Sprintf("%s is working...", roleLabel))

	start := time.Now()
	response, err := agent.Execute(ctx, *handoff)
	if err != nil {
		if o.hooks.IsKilled() {
			return flowStepResult{}, fmt.Errorf("workflow killed")
		}
		logging.Error("agent execution failed", err, "role", role, "task_id", execState.state.Task.ID)
		o.emitError(err)
		return flowStepResult{}, err
	}

	postResult := o.hooks.Emit(ctx, HookEvent{
		Phase:       HookPhasePostAgent,
		TaskID:      execState.state.Task.ID,
		CurrentRole: role,
		Response:    &response,
		Handoff:     handoff,
	})
	o.emitHookNotify(HookPhasePostAgent, role, execState.state.Task.ID)
	if postResult.Kill {
		return flowStepResult{}, postResult.Error
	}
	if postResult.ModifiedResponse != nil {
		response = *postResult.ModifiedResponse
	}
	logging.AgentComplete(string(role), execState.state.Task.ID, response.DurationMS, response.TokensUsed)

	execState.totalTokens += response.TokensUsed
	execState.promptTokens += response.TokensUsed / 2
	execState.completionTokens += response.TokensUsed - (response.TokensUsed / 2)
	o.emitMetrics(stream.MetricsSnapshot{
		TotalTokens:      execState.totalTokens,
		PromptTokens:     execState.promptTokens,
		CompletionTokens: execState.completionTokens,
		EstimatedCostUSD: estimateCostUSD(execState.totalTokens),
		ElapsedTime:      time.Since(execState.workflowStart),
		APICallsCount:    execState.stepCount,
		AgentCycles:      execState.stepCount,
		CurrentAgent:     string(role),
	})
	if strings.TrimSpace(response.Content) != "" {
		separator := ""
		if execState.stepCount > 1 {
			separator = "\n\n"
		}
		header := fmt.Sprintf("[%s]", strings.ToUpper(roleLabel))
		o.emitTokenChunk(string(role), separator+header+"\n"+response.Content+"\n", true)
	}

	modelProvider, modelName, profileName, modelEffort := o.modelInfoForRole(role)
	outcome := deriveAgentOutcome(role, response)
	handoff.Metadata = types.HMetadata{
		TokensUsed:   response.TokensUsed,
		Model:        modelProvider,
		ModelName:    modelName,
		ModelProfile: profileName,
		ModelEffort:  modelEffort,
		DurationMS:   time.Since(start).Milliseconds(),
		Confidence:   response.Confidence,
		Uncertainty:  response.Uncertainty,
		RVRTaskType:  o.roleTaskTypes[role],
		Sandbox:      handoffCtx.Sandbox,
		Capabilities: append([]string(nil), handoffCtx.Capabilities...),
		FlowID:       execState.bundle.Flow.ID,
		ProfileID:    execState.bundle.Profile.ID,
		PolicyID:     execState.bundle.Policy.ID,
		StepID:       stateID,
		StepType:     string(stateDef.Type),
		Outcome:      outcome,
	}

	execState.artifacts = ctxpkg.MergeArtifacts(execState.artifacts, response.Artifacts)
	handoff.Artifacts = execState.artifacts

	if err := o.persistAgentArtifacts(execState.state.Task, role, handoffCtx, response, execState.artifacts); err != nil {
		return flowStepResult{}, err
	}

	nextState := resolveOutcomeTarget(stateDef, outcome)
	if nextState == "" {
		nextState = stateDef.Next
	}
	if nextState != "" {
		handoff.ToRole = roleForState(execState.bundle.Flow.States[nextState])
	} else {
		handoff.ToRole = role
	}

	execState.state.Handoffs = append(execState.state.Handoffs, *handoff)
	if err := o.store.SaveHandoff(execState.state.Task.ID, *handoff); err != nil {
		logging.Error("failed to save handoff", err, "task_id", execState.state.Task.ID)
	}
	if nextState != "" {
		o.emitHandoff(string(role), string(handoff.ToRole), fmt.Sprintf("Transitioning to %s", nextState))
	}

	if role == types.RoleReviewer && outcome == "changes_requested" {
		execState.state.ReviewCycles++
		if execState.state.ReviewCycles > execState.maxReviewCycles {
			return flowStepResult{}, fmt.Errorf("exceeded max review cycles (%d)", execState.maxReviewCycles)
		}
	}

	payload := map[string]any{
		"content":       response.Content,
		"artifacts":     response.Artifacts,
		"tokens_used":   response.TokensUsed,
		"duration_ms":   response.DurationMS,
		"model":         modelProvider,
		"model_name":    modelName,
		"model_profile": profileName,
		"outcome":       outcome,
	}
	return flowStepResult{
		next:    nextState,
		outcome: outcome,
		payload: payload,
	}, nil
}

func (o *Orchestrator) executeShellFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	cmd := exec.CommandContext(ctx, stateDef.Command[0], stateDef.Command[1:]...)
	cmd.Dir = resolveWorkingDir(o.repoRoot, stateDef.WorkingDir)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	output := strings.TrimSpace(stdout.String())
	errOutput := strings.TrimSpace(stderr.String())
	if err != nil {
		if errOutput != "" {
			return flowStepResult{}, fmt.Errorf("shell step %s failed: %s", stateID, errOutput)
		}
		return flowStepResult{}, err
	}
	payload := map[string]any{
		"command": append([]string(nil), stateDef.Command...),
		"output":  output,
		"stderr":  errOutput,
		"outcome": "completed",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "completed", "")
}

func (o *Orchestrator) executeMCPFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	if o.mcpExecutor == nil {
		return flowStepResult{}, fmt.Errorf("mcp executor not configured for state %s", stateID)
	}
	call := MCPToolCall{
		Server: stateDef.Server,
		Tool:   stateDef.Tool,
		Input:  resolveInputMap(stateDef.Input, execState.state.State, execState.request, execState.state.Task, execState.artifacts),
	}
	result, err := o.mcpExecutor.ExecuteMCP(ctx, call)
	if err != nil {
		return flowStepResult{}, err
	}
	payload := map[string]any{
		"server":  call.Server,
		"tool":    call.Tool,
		"input":   call.Input,
		"output":  result.Output,
		"outcome": "completed",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "completed", "")
}

func (o *Orchestrator) executeApprovalFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	options := stateDef.Options
	if len(options) == 0 {
		options = []string{"approve", "return-to-step", "reject"}
	}
	decision := types.ApprovalDecision{}
	if seeded, ok := execState.request.Approvals[stateID]; ok {
		decision = seeded
	} else if o.stream != nil {
		resp := o.stream.RequestDecision(stream.DecisionRequest{
			ID:      stateID,
			Title:   "Approval Required",
			Prompt:  o.taskDescriptionForState(execState, stateDef),
			Options: slices.Clone(options),
		})
		decision = approvalDecisionFromHuman(resp, stateDef)
	} else {
		switch strings.ToLower(strings.TrimSpace(stateDef.IfUnattended)) {
		case "approve", "":
			decision.Decision = "approve"
		case "reject":
			decision.Decision = "reject"
		case "return-to-step":
			decision.Decision = "return-to-step"
			decision.ReturnTo = stateDef.ReturnTo
		default:
			return flowStepResult{}, fmt.Errorf("approval state %s requires input", stateID)
		}
		decision.Note = "auto decision in non-interactive mode"
	}

	outcome := normalizeApprovalOutcome(decision.Decision)
	nextState := resolveOutcomeTarget(stateDef, outcome)
	if outcome == "return-to-step" {
		if strings.TrimSpace(decision.ReturnTo) != "" {
			nextState = decision.ReturnTo
		} else if strings.TrimSpace(stateDef.ReturnTo) != "" {
			nextState = stateDef.ReturnTo
		}
	}
	payload := map[string]any{
		"decision":  outcome,
		"note":      decision.Note,
		"return_to": decision.ReturnTo,
		"outcome":   outcome,
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, outcome, nextState)
}

func (o *Orchestrator) executeChoiceFlowState(execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	for _, choice := range stateDef.Cases {
		actual := resolveChoiceValue(execState.state.State, execState.request, execState.state.Task, execState.artifacts, choice.Key)
		if valueMatches(actual, choice.Equals) {
			payload := map[string]any{
				"key":     choice.Key,
				"value":   actual,
				"outcome": choice.Next,
			}
			return flowStepResult{next: choice.Next, outcome: "matched", payload: payload}, nil
		}
	}
	if stateDef.Default == "" {
		return flowStepResult{}, fmt.Errorf("choice state %s had no matching case and no default", stateID)
	}
	return flowStepResult{
		next:    stateDef.Default,
		outcome: "default",
		payload: map[string]any{"outcome": "default", "next": stateDef.Default},
	}, nil
}

func (o *Orchestrator) executeWaitFlowState(ctx context.Context, stateDef FlowState) (flowStepResult, error) {
	duration, err := time.ParseDuration(stateDef.Duration)
	if err != nil {
		return flowStepResult{}, fmt.Errorf("parse wait duration: %w", err)
	}
	select {
	case <-ctx.Done():
		return flowStepResult{}, ctx.Err()
	case <-time.After(duration):
	}
	return flowStepResult{
		next:    stateDef.Next,
		outcome: "waited",
		payload: map[string]any{"duration": duration.String(), "outcome": "waited"},
	}, nil
}

func (o *Orchestrator) executeParallelFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	branchIDs := make([]string, 0, len(stateDef.Branches))
	for branchID := range stateDef.Branches {
		branchIDs = append(branchIDs, branchID)
	}
	slices.Sort(branchIDs)
	branches := make(map[string]any, len(branchIDs))
	for _, branchID := range branchIDs {
		branchState := stateDef.Branches[branchID]
		branchExec := *execState
		branchExec.artifacts = cloneArtifacts(execState.artifacts)
		result, err := o.executeFlowStateOnce(ctx, &branchExec, stateID+"."+branchID, branchState)
		if err != nil {
			return flowStepResult{}, err
		}
		branches[branchID] = result.payload
	}
	payload := map[string]any{
		"branches": branches,
		"outcome":  "completed",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "completed", "")
}

func (o *Orchestrator) executeCompensationFlowState(ctx context.Context, execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	target, ok := execState.bundle.Flow.States[stateDef.Run]
	if !ok {
		return flowStepResult{}, fmt.Errorf("compensation target %s not found", stateDef.Run)
	}
	result, err := o.executeFlowStateOnce(ctx, execState, stateDef.Run, target)
	if err != nil {
		return flowStepResult{}, err
	}
	payload := map[string]any{
		"run":     stateDef.Run,
		"result":  result.payload,
		"outcome": "compensated",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "compensated", "")
}

func (o *Orchestrator) executeReportFlowState(execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	var b strings.Builder
	title := strings.ReplaceAll(stateID, "_", " ")
	b.WriteString("# ")
	b.WriteString(strings.Title(title))
	b.WriteString("\n\n")
	for _, section := range stateDef.Sections {
		b.WriteString("## ")
		b.WriteString(section.Title)
		b.WriteString("\n")
		value := section.Value
		if strings.TrimSpace(section.Ref) != "" {
			resolved := resolveChoiceValue(execState.state.State, execState.request, execState.state.Task, execState.artifacts, section.Ref)
			value = fmt.Sprint(resolved)
		}
		if strings.TrimSpace(value) == "" {
			value = "(empty)"
		}
		b.WriteString(value)
		b.WriteString("\n\n")
	}
	report := strings.TrimSpace(b.String())
	name := stateDef.Artifact
	if strings.TrimSpace(name) == "" {
		name = stateID
	}
	if execState.artifacts.Reports == nil {
		execState.artifacts.Reports = map[string]string{}
	}
	execState.artifacts.Reports[name] = report
	if _, err := o.store.SaveNamedArtifact(execState.state.Task.ID, name, report); err != nil {
		return flowStepResult{}, err
	}
	payload := map[string]any{
		"artifact": name,
		"report":   report,
		"outcome":  "reported",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "reported", "")
}

func (o *Orchestrator) executeArtifactFlowState(execState *flowExecution, stateID string, stateDef FlowState) (flowStepResult, error) {
	value := stateDef.Value
	if strings.TrimSpace(stateDef.Ref) != "" {
		value = resolveChoiceValue(execState.state.State, execState.request, execState.state.Task, execState.artifacts, stateDef.Ref)
	}
	if err := applyNamedArtifact(&execState.artifacts, stateDef.Artifact, value); err != nil {
		return flowStepResult{}, err
	}
	if _, err := o.store.SaveNamedArtifact(execState.state.Task.ID, stateDef.Artifact, value); err != nil {
		return flowStepResult{}, err
	}
	payload := map[string]any{
		"artifact": stateDef.Artifact,
		"value":    value,
		"outcome":  "stored",
	}
	return o.finishSystemStep(execState, stateID, stateDef, payload, "stored", "")
}

func (o *Orchestrator) finishSystemStep(execState *flowExecution, stateID string, stateDef FlowState, payload map[string]any, outcome string, nextOverride string) (flowStepResult, error) {
	fromRole := roleForState(stateDef)
	toRole := fromRole
	next := nextOverride
	if next == "" {
		next = resolveOutcomeTarget(stateDef, outcome)
	}
	if next != "" {
		toRole = roleForState(execState.bundle.Flow.States[next])
	}
	handoff := ctxpkg.NewHandoff(
		execState.state.Task.ID,
		fromRole,
		toRole,
		types.HContext{
			TaskDescription: o.taskDescriptionForState(execState, stateDef),
			Sandbox:         execState.state.Task.Sandbox,
			Capabilities:    append([]string(nil), execState.state.Task.Capabilities...),
		},
		execState.artifacts,
		types.HMetadata{
			Sandbox:      execState.state.Task.Sandbox,
			Capabilities: append([]string(nil), execState.state.Task.Capabilities...),
			FlowID:       execState.bundle.Flow.ID,
			ProfileID:    execState.bundle.Profile.ID,
			PolicyID:     execState.bundle.Policy.ID,
			StepID:       stateID,
			StepType:     string(stateDef.Type),
			Outcome:      outcome,
		},
	)
	execState.state.Handoffs = append(execState.state.Handoffs, *handoff)
	if err := o.store.SaveHandoff(execState.state.Task.ID, *handoff); err != nil {
		logging.Error("failed to save handoff", err, "task_id", execState.state.Task.ID, "state_id", stateID)
	}
	return flowStepResult{
		next:    next,
		outcome: outcome,
		payload: payload,
	}, nil
}

func (o *Orchestrator) persistWorkflowState(state types.WorkflowState) error {
	return o.store.SaveWorkflowState(state.Task.ID, state)
}

func (o *Orchestrator) completeConfiguredWorkflow(state types.WorkflowState, artifacts types.HArtifacts) (types.WorkflowResult, error) {
	logging.WorkflowComplete(state.Task.ID, true, state.ReviewCycles)
	o.emitProgress("Complete", 100, "Workflow completed successfully")
	o.emitDone()

	task := state.Task
	task.Status = types.TaskStatusCompleted
	if err := o.store.UpdateTaskStatus(task.ID, types.TaskStatusCompleted); err != nil {
		logging.Error("failed to update task status", err, "task_id", task.ID)
	}
	if err := o.persistWorkflowState(state); err != nil {
		logging.Error("failed to save workflow state", err, "task_id", task.ID)
	}
	if path, err := o.store.SaveTaskSummary(task.ID, task, artifacts); err != nil {
		logging.Error("failed to save task summary", err, "task_id", task.ID)
	} else {
		logging.Info("saved task summary", "path", path)
	}
	o.hooks.Emit(context.Background(), HookEvent{
		Phase:       HookPhaseWorkflowEnd,
		TaskID:      task.ID,
		CurrentRole: state.CurrentRole,
		Metadata:    map[string]any{"success": true},
	})
	o.emitHookNotify(HookPhaseWorkflowEnd, state.CurrentRole, task.ID)
	return types.WorkflowResult{
		Task:      task,
		Handoffs:  state.Handoffs,
		Success:   true,
		Artifacts: artifacts,
		State:     state.State,
	}, nil
}

func (o *Orchestrator) abortConfiguredWorkflow(state types.WorkflowState, artifacts types.HArtifacts, err error) (types.WorkflowResult, error) {
	errMsg := "workflow aborted"
	if err != nil {
		errMsg = err.Error()
	}
	o.emitProgress("Aborted", 0, errMsg)
	o.emitError(err)
	o.emitDone()

	if updateErr := o.store.UpdateTaskStatus(state.Task.ID, types.TaskStatusFailed); updateErr != nil {
		logging.Error("failed to update task status", updateErr, "task_id", state.Task.ID)
	}
	if persistErr := o.persistWorkflowState(state); persistErr != nil {
		logging.Error("failed to save workflow state", persistErr, "task_id", state.Task.ID)
	}
	o.hooks.Emit(context.Background(), HookEvent{
		Phase:       HookPhaseWorkflowEnd,
		TaskID:      state.Task.ID,
		CurrentRole: state.CurrentRole,
		Metadata: map[string]any{
			"success": false,
			"error":   errMsg,
		},
	})
	o.emitHookNotify(HookPhaseWorkflowEnd, state.CurrentRole, state.Task.ID)
	return types.WorkflowResult{
		Task:      state.Task,
		Handoffs:  state.Handoffs,
		Success:   false,
		Error:     errMsg,
		Artifacts: artifacts,
		State:     state.State,
	}, err
}

func (o *Orchestrator) persistAgentArtifacts(task types.Task, role types.Role, handoffCtx types.HContext, response types.AgentResponse, artifacts types.HArtifacts) error {
	if role == types.RoleImplementer {
		targetPath := extractTargetPath(task.Description)
		var targetContent string
		var targetContentErr error
		if targetPath != "" {
			targetContent, targetContentErr = agents.SanitizeTargetFileOutput(response.Content, targetPath)
			if targetContentErr != nil {
				if _, err := o.saveRawOutputArtifact(task.ID, response.Content); err != nil {
					logging.Error("failed to save raw output artifact", err, "task_id", task.ID)
				}
				if sandboxAllowsWorkspaceWrite(handoffCtx.Sandbox) {
					return fmt.Errorf("unsafe target file content for %s: %w", targetPath, targetContentErr)
				}
			}
		}

		files := extractFiles(response.Artifacts)
		if len(files) > 0 {
			matchedTarget := targetPath == ""
			for rawPath, content := range files {
				cleanPath := cleanRelativePath(rawPath)
				if cleanPath == "" {
					continue
				}
				if targetPath != "" && cleanPath == targetPath {
					matchedTarget = true
				}
				if _, err := o.store.SaveGeneratedCode(task.ID, cleanPath, content); err != nil {
					logging.Error("failed to save code artifact", err, "task_id", task.ID)
				}
				if !sandboxAllowsWorkspaceWrite(handoffCtx.Sandbox) {
					continue
				}
				oldContent, existed := readFileIfExists(cleanPath)
				if err := writeWorkspaceFile(cleanPath, content); err != nil {
					logging.Error("failed to write task output", err, "task_id", task.ID, "path", cleanPath)
				} else {
					o.emitCode(cleanPath, content, detectLanguage(cleanPath))
					if oldContent != content {
						action := "add"
						if existed {
							action = "modify"
						}
						o.emitFileTree(action, cleanPath, false, int64(len(content)))
						o.emitDiff(cleanPath, oldContent, content, simpleDiffHunks(oldContent, content))
					}
				}
			}
			if targetPath != "" && !matchedTarget {
				if sandboxAllowsWorkspaceWrite(handoffCtx.Sandbox) {
					return fmt.Errorf("structured file output did not include required target path %s", targetPath)
				}
			}
		} else if artifacts.Code != "" {
			if _, err := o.store.SaveGeneratedCode(task.ID, "", artifacts.Code); err != nil {
				logging.Error("failed to save code artifact", err, "task_id", task.ID)
			}
			if targetPath != "" && sandboxAllowsWorkspaceWrite(handoffCtx.Sandbox) && targetContentErr == nil {
				oldContent, existed := readFileIfExists(targetPath)
				if err := writeWorkspaceFile(targetPath, targetContent); err != nil {
					logging.Error("failed to write task output", err, "task_id", task.ID, "path", targetPath)
				} else {
					o.emitCode(targetPath, targetContent, detectLanguage(targetPath))
					if oldContent != targetContent {
						action := "add"
						if existed {
							action = "modify"
						}
						o.emitFileTree(action, targetPath, false, int64(len(targetContent)))
						o.emitDiff(targetPath, oldContent, targetContent, simpleDiffHunks(oldContent, targetContent))
					}
				}
			}
		}
	}

	if artifacts.DesignDoc != "" && role == types.RoleArchitect {
		if _, err := o.store.SaveDesignDoc(task.ID, artifacts.DesignDoc); err != nil {
			logging.Error("failed to save design doc", err, "task_id", task.ID)
		}
	}
	if artifacts.ReviewFeedback != "" && role == types.RoleReviewer {
		if _, err := o.store.SaveReviewFeedback(task.ID, artifacts.ReviewFeedback); err != nil {
			logging.Error("failed to save review feedback", err, "task_id", task.ID)
		}
	}
	return nil
}

func (o *Orchestrator) taskDescriptionForState(execState *flowExecution, stateDef FlowState) string {
	if prompt, ok := stateDef.Input["prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
		return prompt
	}
	if prompt, ok := stateDef.Input["task"].(string); ok && strings.TrimSpace(prompt) != "" {
		return prompt
	}
	return execState.request.Description
}

func roleForState(state FlowState) types.Role {
	switch state.Type {
	case FlowStateAgent:
		role, err := parseRole(state.Role)
		if err != nil {
			return types.RoleSystem
		}
		return role
	case FlowStateApproval:
		return types.RoleHuman
	default:
		return types.RoleSystem
	}
}

func deriveAgentOutcome(role types.Role, response types.AgentResponse) string {
	switch role {
	case types.RoleReviewer:
		return parseReviewerVerdict(response.Content)
	default:
		if response.NextRole == nil {
			return "completed"
		}
		return string(*response.NextRole)
	}
}

func parseReviewerVerdict(content string) string {
	upper := strings.ToUpper(content)
	switch {
	case strings.Contains(upper, "CHANGES_NEEDED"):
		return "changes_requested"
	case strings.Contains(upper, "APPROVED"):
		return "approved"
	default:
		return "completed"
	}
}

func parseRetryBackoff(policy *FlowRetryPolicy) time.Duration {
	if policy == nil || strings.TrimSpace(policy.Backoff) == "" {
		return 0
	}
	duration, err := time.ParseDuration(policy.Backoff)
	if err != nil {
		return 0
	}
	return duration
}

func resolveWorkingDir(repoRoot string, workingDir string) string {
	trimmed := strings.TrimSpace(workingDir)
	if trimmed == "" {
		return repoRoot
	}
	if filepath.IsAbs(trimmed) {
		return trimmed
	}
	return filepath.Join(repoRoot, trimmed)
}

func approvalDecisionFromHuman(resp stream.HumanDecision, stateDef FlowState) types.ApprovalDecision {
	switch resp.Action {
	case stream.DecisionApprove:
		return types.ApprovalDecision{Decision: "approve", Note: resp.Comment}
	case stream.DecisionReject:
		decision := "reject"
		if strings.TrimSpace(stateDef.ReturnTo) != "" {
			decision = "return-to-step"
		}
		return types.ApprovalDecision{Decision: decision, Note: resp.Comment, ReturnTo: stateDef.ReturnTo}
	case stream.DecisionEdit:
		decision := "approve"
		if strings.TrimSpace(stateDef.ReturnTo) != "" {
			decision = "return-to-step"
		}
		note := strings.TrimSpace(resp.Comment)
		if strings.TrimSpace(resp.Edited) != "" {
			if note != "" {
				note += "\n\n"
			}
			note += resp.Edited
		}
		return types.ApprovalDecision{Decision: decision, Note: note, ReturnTo: stateDef.ReturnTo}
	default:
		return types.ApprovalDecision{Decision: "approve"}
	}
}

func normalizeApprovalOutcome(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "approve", "approved":
		return "approve"
	case "return", "return-to-step", "changes_requested", "request_changes":
		return "return-to-step"
	case "reject", "rejected":
		return "reject"
	default:
		return "approve"
	}
}

func applyNamedArtifact(artifacts *types.HArtifacts, name string, value any) error {
	if artifacts.Reports == nil {
		artifacts.Reports = map[string]string{}
	}
	if artifacts.Data == nil {
		artifacts.Data = map[string]any{}
	}

	switch strings.TrimSpace(name) {
	case "design_doc":
		artifacts.DesignDoc = fmt.Sprint(value)
	case "code":
		artifacts.Code = fmt.Sprint(value)
	case "review_feedback":
		artifacts.ReviewFeedback = fmt.Sprint(value)
	case "notes":
		artifacts.Notes = fmt.Sprint(value)
	default:
		switch typed := value.(type) {
		case string:
			artifacts.Reports[name] = typed
		default:
			artifacts.Data[name] = typed
		}
	}
	return nil
}

func cloneArtifacts(in types.HArtifacts) types.HArtifacts {
	out := in
	if len(in.Interfaces) > 0 {
		out.Interfaces = slices.Clone(in.Interfaces)
	}
	if len(in.Reports) > 0 {
		out.Reports = make(map[string]string, len(in.Reports))
		for key, value := range in.Reports {
			out.Reports[key] = value
		}
	}
	if len(in.Data) > 0 {
		out.Data = make(map[string]any, len(in.Data))
		for key, value := range in.Data {
			out.Data[key] = value
		}
	}
	return out
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}
