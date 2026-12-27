package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func StartTask(db *sql.DB, now func() time.Time) rpc.TaskStarter {
	return func(ctx context.Context, params rpc.TaskStartParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "task-start", "step-started", func(tx *sql.Tx, step *transitionScope, at int64) (any, error) {
			w, state, err := currentTask(ctx, tx, params)
			if err != nil {
				return nil, err
			}
			if err := w.checkEligibility(state); err != nil {
				return nil, err
			}
			if state.stepID.Valid {
				return nil, rpc.ErrTaskClaimed
			}
			step.invocation = params.InvocationID
			step.TaskID = &params.TaskID
			step.actor = &params.Actor
			step.revision = &w.view.Revision
			return openStep(ctx, tx, step, at, "implementation")
		})
	}
}

func currentTask(ctx context.Context, tx *sql.Tx, params rpc.TaskStartParams) (workflow, taskState, error) {
	w, state, err := loadCurrentTask(ctx, tx, params)
	if err == nil && state.Status == "closed" {
		return w, state, rpc.ErrScopeClosed
	}
	return w, state, err
}

func loadCurrentTask(ctx context.Context, tx *sql.Tx, params rpc.TaskStartParams) (workflow, taskState, error) {
	w, err := readWorkflow(ctx, tx, params.SessionID, params.TaskID)
	if err != nil {
		return w, taskState{}, err
	}
	if w.identity.Revision == nil {
		return w, taskState{}, rpc.ErrPlanNotFound
	}
	if len(w.tasks) == 0 {
		return w, taskState{}, rpc.ErrTaskNotFound
	}
	state := w.tasks[0]
	if params.IfVersion != nil && *params.IfVersion != state.version {
		return w, state, rpc.ErrStaleTask
	}
	return w, state, nil
}

func (w workflow) checkEligibility(state taskState) error {
	if w.view.paused {
		return rpc.ErrTaskBlocked
	}
	if w.view.Approval != "approved" {
		return rpc.ErrApprovalRequired
	}
	if w.checkpointBlocker != "" {
		return fmt.Errorf("%w. %s", rpc.ErrTaskBlocked, w.blockerReason())
	}
	if task := w.earlierReview; task != nil {
		return fmt.Errorf("%w. Pending review #%d for task #%d", rpc.ErrTaskBlocked, task.review.EventID, task.TaskID)
	}
	if !state.eligible() {
		return rpc.ErrTaskBlocked
	}
	return nil
}
