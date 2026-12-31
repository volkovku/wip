package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func FinishStep(db *sql.DB, now func() time.Time) rpc.StepFinisher {
	return func(ctx context.Context, params rpc.StepFinishParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "step-finish", "step-finished", func(tx *sql.Tx, step *transitionScope, at int64) (any, error) {
			step.StepID = params.StepID
			observed := params.Outcome == "interrupted"
			err := tx.QueryRowContext(ctx, `UPDATE steps SET finished_at=?,outcome=?,finish_observed=?
 WHERE session_id=? AND step_id=? AND finished_at IS NULL RETURNING task_id`, at, params.Outcome, observed, step.SessionID, step.StepID).Scan(&step.TaskID)
			if errors.Is(err, sql.ErrNoRows) {
				var exists bool
				err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM steps WHERE session_id=? AND step_id=?)", step.SessionID, step.StepID).Scan(&exists)
				if err != nil {
					return nil, err
				}
				if exists {
					return nil, rpc.ErrStepFinished
				}
				return nil, rpc.ErrStepNotFound
			}
			if err != nil {
				return nil, err
			}
			if step.TaskID != nil {
				if err := tx.QueryRowContext(ctx, `SELECT e.revision,e.actor_id FROM events e WHERE e.session_id=? AND e.step_id=? AND e.kind='step-started' AND EXISTS (SELECT 1 FROM events m WHERE m.session_id=e.session_id AND m.task_id=e.task_id AND m.kind='testing-task-added')`, step.SessionID, step.StepID).Scan(&step.revision, &step.actor); err != nil && !errors.Is(err, sql.ErrNoRows) {
					return nil, err
				}
			}
			if step.TaskID != nil && params.Outcome == "succeeded" {
				if step.revision != nil {
					if err := checkTestingFinish(ctx, tx, step); err != nil {
						return nil, err
					}
				}
				var review bool
				if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM events WHERE session_id=? AND task_id=? AND kind='review-task-added')", step.SessionID, step.TaskID).Scan(&review); err != nil {
					return nil, err
				}
				if review {
					return nil, fmt.Errorf("%w. Submit the review decision or correction check to close this attempt", rpc.ErrSessionPending)
				}
				if err := checkDeliveryFinish(ctx, tx, step); err != nil {
					return nil, err
				}
			}
			return rpc.StepFinishResult{StepIdentity: step.StepIdentity, FinishedAt: time.UnixMicro(at).UTC().Format(time.RFC3339Nano), Outcome: params.Outcome, FinishObserved: observed}, nil
		})
	}
}
