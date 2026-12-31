package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func StartStep(db *sql.DB, now func() time.Time) rpc.StepStarter {
	return func(ctx context.Context, params rpc.StepStartParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "step-start", "step-started", func(tx *sql.Tx, step *transitionScope, at int64) (any, error) {
			var paused bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM session_pauses WHERE session_id=?)", params.SessionID).Scan(&paused); err != nil {
				return nil, err
			}
			if paused {
				return nil, rpc.ErrSessionPaused
			}
			if params.ReviewTask != nil {
				return startReviewStep(ctx, tx, step, at, params)
			}
			if params.TestingTask != nil {
				return startTestingStep(ctx, tx, step, at, params)
			}
			if params.DeliveryTask != nil {
				return startDelivery(ctx, tx, step, at, params)
			}
			step.TaskID = params.TaskID
			return openStep(ctx, tx, step, at, params.Name)
		})
	}
}

// Preserve pre-plan task scopes and otherwise require membership in the
// workflow definition, including the approved base during a draft.
func scopedTask(ctx context.Context, tx *sql.Tx, session string, taskID int64) (string, error) {
	view, _, err := loadWorkflowPlan(ctx, tx, session)
	if err != nil && err != rpc.ErrPlanNotFound {
		return "", err
	}
	var state string
	err = tx.QueryRowContext(ctx, `SELECT state FROM tasks WHERE session_id=? AND task_id=?
 AND NOT EXISTS (SELECT 1 FROM retired_tasks WHERE session_id=tasks.session_id AND task_id=tasks.task_id)
 AND (?=0 OR EXISTS (SELECT 1 FROM json_each(?,'$.Tasks') WHERE json_extract(value,'$.ID')=tasks.task_id))`, session, taskID, view.Revision, view.definition).Scan(&state)
	if err == sql.ErrNoRows {
		return "", rpc.ErrTaskNotFound
	}
	return state, err
}

func openStep(ctx context.Context, tx *sql.Tx, step *transitionScope, at int64, name string) (rpc.StepStartResult, error) {
	if step.TaskID != nil {
		task, err := scopedTask(ctx, tx, step.SessionID, *step.TaskID)
		if err != nil {
			return rpc.StepStartResult{}, err
		}
		if task == "closed" {
			return rpc.StepStartResult{}, rpc.ErrScopeClosed
		}
	}
	return insertStep(ctx, tx, step, at, name)
}

func insertStep(ctx context.Context, tx *sql.Tx, step *transitionScope, at int64, name string) (rpc.StepStartResult, error) {
	err := tx.QueryRowContext(ctx, `INSERT INTO steps(session_id,task_id,name,started_at) VALUES (?,?,?,?) RETURNING step_id`, step.SessionID, step.TaskID, name, at).Scan(&step.StepID)
	if err != nil {
		return rpc.StepStartResult{}, err
	}
	return rpc.StepStartResult{StepIdentity: step.StepIdentity, StartedAt: time.UnixMicro(at).UTC().Format(time.RFC3339Nano)}, nil
}
