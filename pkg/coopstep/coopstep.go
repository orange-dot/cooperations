// Package coopstep exposes Cooperations' durable step/resume runtime for
// external operator shells such as n8n.
package coopstep

import (
	"context"

	"cooperations/internal/orchestrator"
	"cooperations/internal/types"
)

type Runtime struct {
	orch *orchestrator.Orchestrator
}

type Result = orchestrator.StepperResult
type PendingApproval = orchestrator.PendingApproval

func New(maxReviewCycles int) (*Runtime, error) {
	orch, err := orchestrator.New(orchestrator.WorkflowConfig{MaxReviewCycles: maxReviewCycles})
	if err != nil {
		return nil, err
	}
	return &Runtime{orch: orch}, nil
}

func (r *Runtime) Start(ctx context.Context, req types.TaskRequest) (Result, error) {
	return r.orch.StartStepper(ctx, req)
}

func (r *Runtime) Resume(ctx context.Context, taskID string, decision types.ApprovalDecision) (Result, error) {
	return r.orch.ResumeStepper(ctx, taskID, decision)
}

func (r *Runtime) Status(taskID string) (Result, error) {
	return r.orch.StepperStatus(taskID)
}
