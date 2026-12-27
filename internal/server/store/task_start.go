package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func StartTask(db *sql.DB, now func() time.Time) rpc.TaskStarter {
	return func(ctx context.Context, params rpc.TaskStartParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "task-start", "step-started", func(tx *sql.Tx, step *transitionScope, at int64) (any, error) {
			current, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			if err != nil {
				return nil, err
			}
			if current.Approval != "approved" {
				return nil, rpc.ErrApprovalRequired
			}
			// The claim’s step-started event identifies its exact step. Finishing that
			// step releases the claim, even after a decision or a new plan revision.
			var member, claimed bool
			err = tx.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM json_each(?,'$.Tasks') WHERE json_extract(value,'$.ID')=?),
 EXISTS(SELECT 1 FROM events e JOIN steps s USING(session_id,step_id)
 WHERE e.session_id=? AND e.task_id=? AND e.kind='step-started' AND s.finished_at IS NULL
 AND EXISTS(SELECT 1 FROM events WHERE session_id=e.session_id AND invocation_id=e.invocation_id AND kind='task-started'))`,
				current.definition, params.TaskID, params.SessionID, params.TaskID).Scan(&member, &claimed)
			if err != nil {
				return nil, err
			}
			if !member {
				return nil, rpc.ErrTaskNotFound
			}
			if claimed {
				return nil, rpc.ErrTaskClaimed
			}
			step.TaskID = &params.TaskID
			step.actor = &params.Actor
			step.revision = &current.Revision
			return openStep(ctx, tx, step, at, "implementation")
		})
	}
}
