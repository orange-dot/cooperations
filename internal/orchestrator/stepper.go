package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cooperations/internal/types"
)

const StepperSchemaVersion = 1

type PendingApproval struct {
	StateID  string   `json:"state_id"`
	Options  []string `json:"options,omitempty"`
	ReturnTo string   `json:"return_to,omitempty"`
	Prompt   string   `json:"prompt,omitempty"`
}

type StepperSnapshot struct {
	SchemaVersion    int                 `json:"schema_version"`
	Request          types.TaskRequest   `json:"request"`
	State            types.WorkflowState `json:"state"`
	Artifacts        types.HArtifacts    `json:"artifacts"`
	CurrentState     string              `json:"current_state"`
	StepCount        int                 `json:"step_count"`
	TotalTokens      int                 `json:"total_tokens"`
	PromptTokens     int                 `json:"prompt_tokens"`
	CompletionTokens int                 `json:"completion_tokens"`
	WorkflowStarted  string              `json:"workflow_started"`
	MaxReviewCycles  int                 `json:"max_review_cycles"`
	PendingApproval  *PendingApproval    `json:"pending_approval,omitempty"`
	Completed        bool                `json:"completed"`
	Failed           bool                `json:"failed"`
	Error            string              `json:"error,omitempty"`
}

type StepperResult struct {
	SchemaVersion      int              `json:"schema_version"`
	Action             string           `json:"action"`
	Task               types.Task       `json:"task"`
	CurrentState       string           `json:"current_state,omitempty"`
	CurrentRole        types.Role       `json:"current_role,omitempty"`
	FlowID             string           `json:"flow_id,omitempty"`
	ProfileID          string           `json:"profile_id,omitempty"`
	PolicyID           string           `json:"policy_id,omitempty"`
	PendingApproval    *PendingApproval `json:"pending_approval,omitempty"`
	HandoffCount       int              `json:"handoff_count"`
	Artifacts          types.HArtifacts `json:"artifacts,omitempty"`
	State              map[string]any   `json:"state,omitempty"`
	StepperSnapshot    string           `json:"stepper_snapshot,omitempty"`
	WorkflowState      string           `json:"workflow_state,omitempty"`
	GeneratedArtifacts string           `json:"generated_artifacts,omitempty"`
	Error              string           `json:"error,omitempty"`
}

// StartStepper starts a task and runs until the next approval, completion, or failure.
func (o *Orchestrator) StartStepper(ctx context.Context, req types.TaskRequest) (StepperResult, error) {
	o.hooks.Reset()
	o.startControlListener(ctx)

	req, err := NormalizeTaskRequest(req)
	if err != nil {
		return StepperResult{}, err
	}
	bundle, err := resolveExecutionBundle(o.repoRoot, req)
	if err != nil {
		return StepperResult{}, err
	}
	req, err = applyExecutionProfile(req, bundle.Profile)
	if err != nil {
		return StepperResult{}, err
	}
	resumeReq := req
	taskReq := req
	taskReq.Profile = bundle.Profile.ID
	taskReq.Flow = bundle.Flow.ID
	taskReq.Policy = bundle.Policy.ID
	if err := ValidateRunnableTaskRequest(taskReq); err != nil {
		return StepperResult{}, err
	}
	if flowHasAgentStates(bundle.Flow) {
		if err := o.configureAgentsForBundle(bundle); err != nil {
			return StepperResult{}, fmt.Errorf("initialize agents: %w", err)
		}
	}

	task, err := o.store.CreateTask(taskReq)
	if err != nil {
		return StepperResult{}, fmt.Errorf("create task: %w", err)
	}
	if err := o.store.UpdateTaskStatus(task.ID, types.TaskStatusInProgress); err != nil {
		return StepperResult{}, fmt.Errorf("update task status: %w", err)
	}

	execState := flowExecution{
		bundle:  bundle,
		request: resumeReq,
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
		maxReviewCycles: maxStepperReviewCycles(bundle.Profile.Defaults.MaxReviewCycles, o.config.MaxReviewCycles),
	}
	if err := o.persistWorkflowState(execState.state); err != nil {
		return StepperResult{}, err
	}
	return o.runStepper(ctx, &execState, bundle.Flow.StartAt)
}

// ResumeStepper resumes a task paused at an approval state.
func (o *Orchestrator) ResumeStepper(ctx context.Context, taskID string, decision types.ApprovalDecision) (StepperResult, error) {
	o.hooks.Reset()
	o.startControlListener(ctx)

	snapshot, err := o.loadStepperSnapshot(taskID)
	if err != nil {
		return StepperResult{}, err
	}
	if snapshot.Completed || snapshot.Failed {
		return o.resultFromSnapshot(snapshot, snapshot.Action()), nil
	}
	if snapshot.PendingApproval == nil {
		return StepperResult{}, fmt.Errorf("task %s is not waiting for approval", taskID)
	}

	req := snapshot.Request
	bundle, err := resolveExecutionBundle(o.repoRoot, req)
	if err != nil {
		return StepperResult{}, err
	}
	if flowHasAgentStates(bundle.Flow) {
		if err := o.configureAgentsForBundle(bundle); err != nil {
			return StepperResult{}, fmt.Errorf("initialize agents: %w", err)
		}
	}

	execState := flowExecution{
		bundle:           bundle,
		request:          req,
		state:            snapshot.State,
		artifacts:        snapshot.Artifacts,
		stepCount:        snapshot.StepCount,
		totalTokens:      snapshot.TotalTokens,
		promptTokens:     snapshot.PromptTokens,
		completionTokens: snapshot.CompletionTokens,
		workflowStart:    parseStepperTime(snapshot.WorkflowStarted),
		maxReviewCycles:  snapshot.MaxReviewCycles,
	}
	if execState.request.Approvals == nil {
		execState.request.Approvals = map[string]types.ApprovalDecision{}
	}
	execState.request.Approvals[snapshot.PendingApproval.StateID] = normalizeStepperDecision(decision, snapshot.PendingApproval)

	stateID := snapshot.PendingApproval.StateID
	stateDef, ok := bundle.Flow.States[stateID]
	if !ok {
		return StepperResult{}, fmt.Errorf("approval state %s no longer exists", stateID)
	}
	result, err := o.executeFlowState(ctx, &execState, stateID, stateDef)
	delete(execState.request.Approvals, stateID)
	if err != nil {
		return o.failStepper(execState, err)
	}
	if result.payload != nil {
		execState.state.State[stateID] = result.payload
	}
	if err := o.persistWorkflowState(execState.state); err != nil {
		return StepperResult{}, err
	}
	return o.runStepper(ctx, &execState, result.next)
}

// StepperStatus returns the saved stepper state for a task.
func (o *Orchestrator) StepperStatus(taskID string) (StepperResult, error) {
	snapshot, err := o.loadStepperSnapshot(taskID)
	if err != nil {
		return StepperResult{}, err
	}
	return o.resultFromSnapshot(snapshot, snapshot.Action()), nil
}

func (o *Orchestrator) runStepper(ctx context.Context, execState *flowExecution, currentID string) (StepperResult, error) {
	for currentID != "" {
		select {
		case <-ctx.Done():
			return o.failStepper(*execState, ctx.Err())
		default:
		}

		stateDef, ok := execState.bundle.Flow.States[currentID]
		if !ok {
			return o.failStepper(*execState, fmt.Errorf("state %s does not exist", currentID))
		}
		execState.state.CurrentState = currentID
		execState.state.CurrentRole = roleForState(stateDef)

		if stateDef.Type == FlowStateApproval && execState.request.Approvals[currentID].Decision == "" {
			pending := pendingApprovalForState(o, execState, currentID, stateDef)
			snapshot := o.snapshotFromExecution(*execState, currentID, pending, false, false, "")
			if err := o.saveStepperSnapshot(snapshot); err != nil {
				return StepperResult{}, err
			}
			if err := o.persistWorkflowState(execState.state); err != nil {
				return StepperResult{}, err
			}
			return o.resultFromSnapshot(snapshot, "waiting_approval"), nil
		}

		result, err := o.executeFlowState(ctx, execState, currentID, stateDef)
		if err != nil {
			return o.failStepper(*execState, err)
		}
		if result.payload != nil {
			execState.state.State[currentID] = result.payload
		}
		if err := o.persistWorkflowState(execState.state); err != nil {
			return StepperResult{}, err
		}

		switch stateDef.Type {
		case FlowStateSucceed:
			return o.completeStepper(*execState)
		case FlowStateFail:
			msg := strings.TrimSpace(stateDef.Message)
			if msg == "" {
				msg = "flow reached fail state"
			}
			return o.failStepper(*execState, errors.New(msg))
		}
		currentID = result.next
	}
	return o.completeStepper(*execState)
}

func (o *Orchestrator) completeStepper(execState flowExecution) (StepperResult, error) {
	task := execState.state.Task
	task.Status = types.TaskStatusCompleted
	execState.state.Task = task
	_ = o.store.UpdateTaskStatus(task.ID, types.TaskStatusCompleted)
	_ = o.persistWorkflowState(execState.state)
	_, _ = o.store.SaveTaskSummary(task.ID, task, execState.artifacts)
	snapshot := o.snapshotFromExecution(execState, execState.state.CurrentState, nil, true, false, "")
	if err := o.saveStepperSnapshot(snapshot); err != nil {
		return StepperResult{}, err
	}
	return o.resultFromSnapshot(snapshot, "completed"), nil
}

func (o *Orchestrator) failStepper(execState flowExecution, err error) (StepperResult, error) {
	msg := "workflow failed"
	if err != nil {
		msg = err.Error()
	}
	task := execState.state.Task
	if task.ID != "" {
		task.Status = types.TaskStatusFailed
		execState.state.Task = task
		_ = o.store.UpdateTaskStatus(task.ID, types.TaskStatusFailed)
		_ = o.persistWorkflowState(execState.state)
	}
	snapshot := o.snapshotFromExecution(execState, execState.state.CurrentState, nil, false, true, msg)
	if task.ID != "" {
		_ = o.saveStepperSnapshot(snapshot)
	}
	return o.resultFromSnapshot(snapshot, "failed"), err
}

func (o *Orchestrator) snapshotFromExecution(execState flowExecution, currentID string, pending *PendingApproval, completed bool, failed bool, errMsg string) StepperSnapshot {
	return StepperSnapshot{
		SchemaVersion:    StepperSchemaVersion,
		Request:          execState.request,
		State:            execState.state,
		Artifacts:        execState.artifacts,
		CurrentState:     currentID,
		StepCount:        execState.stepCount,
		TotalTokens:      execState.totalTokens,
		PromptTokens:     execState.promptTokens,
		CompletionTokens: execState.completionTokens,
		WorkflowStarted:  execState.workflowStart.UTC().Format(time.RFC3339),
		MaxReviewCycles:  execState.maxReviewCycles,
		PendingApproval:  pending,
		Completed:        completed,
		Failed:           failed,
		Error:            errMsg,
	}
}

func (o *Orchestrator) saveStepperSnapshot(snapshot StepperSnapshot) error {
	if snapshot.State.Task.ID == "" {
		return fmt.Errorf("stepper snapshot missing task id")
	}
	return o.store.SaveStepperSnapshot(snapshot.State.Task.ID, snapshot)
}

func (o *Orchestrator) loadStepperSnapshot(taskID string) (StepperSnapshot, error) {
	var snapshot StepperSnapshot
	ok, err := o.store.LoadStepperSnapshot(taskID, &snapshot)
	if err != nil {
		return StepperSnapshot{}, err
	}
	if !ok {
		return StepperSnapshot{}, fmt.Errorf("stepper snapshot not found for task %s", taskID)
	}
	if snapshot.SchemaVersion != StepperSchemaVersion {
		return StepperSnapshot{}, fmt.Errorf("unsupported stepper snapshot schema_version %d", snapshot.SchemaVersion)
	}
	return snapshot, nil
}

func (o *Orchestrator) resultFromSnapshot(snapshot StepperSnapshot, action string) StepperResult {
	taskID := snapshot.State.Task.ID
	generated := ""
	if taskID != "" {
		generated = o.store.TaskOutputDir(taskID)
	}
	return StepperResult{
		SchemaVersion:      StepperSchemaVersion,
		Action:             action,
		Task:               snapshot.State.Task,
		CurrentState:       snapshot.CurrentState,
		CurrentRole:        snapshot.State.CurrentRole,
		FlowID:             snapshot.State.FlowID,
		ProfileID:          snapshot.State.ProfileID,
		PolicyID:           snapshot.State.PolicyID,
		PendingApproval:    snapshot.PendingApproval,
		HandoffCount:       len(snapshot.State.Handoffs),
		Artifacts:          snapshot.Artifacts,
		State:              snapshot.State.State,
		StepperSnapshot:    o.store.StepperSnapshotPath(taskID),
		WorkflowState:      o.store.WorkflowStatePath(taskID),
		GeneratedArtifacts: generated,
		Error:              snapshot.Error,
	}
}

func (s StepperSnapshot) Action() string {
	switch {
	case s.Completed:
		return "completed"
	case s.Failed:
		return "failed"
	case s.PendingApproval != nil:
		return "waiting_approval"
	default:
		return "in_progress"
	}
}

func pendingApprovalForState(o *Orchestrator, execState *flowExecution, stateID string, stateDef FlowState) *PendingApproval {
	options := stateDef.Options
	if len(options) == 0 {
		options = []string{"approve", "return-to-step", "reject"}
	}
	return &PendingApproval{
		StateID:  stateID,
		Options:  append([]string(nil), options...),
		ReturnTo: stateDef.ReturnTo,
		Prompt:   o.taskDescriptionForState(execState, stateDef),
	}
}

func normalizeStepperDecision(decision types.ApprovalDecision, pending *PendingApproval) types.ApprovalDecision {
	out := types.ApprovalDecision{
		Decision: strings.ToLower(strings.TrimSpace(decision.Decision)),
		Note:     strings.TrimSpace(decision.Note),
		ReturnTo: strings.TrimSpace(decision.ReturnTo),
	}
	switch out.Decision {
	case "edit", "return", "changes_requested", "request_changes":
		out.Decision = "return-to-step"
	case "approve", "approved", "reject", "rejected", "return-to-step":
	default:
		out.Decision = "reject"
	}
	if out.Decision == "return-to-step" && out.ReturnTo == "" && pending != nil {
		out.ReturnTo = pending.ReturnTo
	}
	return out
}

func flowHasAgentStates(flow FlowDefinition) bool {
	for _, state := range flow.States {
		if state.Type == FlowStateAgent {
			return true
		}
		for _, branch := range state.Branches {
			if branch.Type == FlowStateAgent {
				return true
			}
		}
	}
	return false
}

func maxStepperReviewCycles(profileValue int, configValue int) int {
	switch {
	case profileValue > 0:
		return profileValue
	case configValue > 0:
		return configValue
	default:
		return 2
	}
}

func parseStepperTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Now()
	}
	return parsed
}
