package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func StartStep(db *sql.DB, now func() time.Time) rpc.StepStarter {
	return func(ctx context.Context, params rpc.StepStartParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "step-start", "step-started", func(tx *sql.Tx, step *transitionScope, at int64) (any, error) {
			step.TaskID = params.TaskID
			if step.TaskID != nil {
				var state string
				err := tx.QueryRowContext(ctx, "SELECT state FROM tasks WHERE session_id=? AND task_id=? AND NOT EXISTS (SELECT 1 FROM retired_tasks WHERE session_id=tasks.session_id AND task_id=tasks.task_id)", step.SessionID, *step.TaskID).Scan(&state)
				if errors.Is(err, sql.ErrNoRows) {
					return nil, rpc.ErrTaskNotFound
				}
				if err != nil {
					return nil, err
				}
				if state != "open" {
					return nil, rpc.ErrScopeClosed
				}
			}
			err := tx.QueryRowContext(ctx, `INSERT INTO steps(session_id,task_id,name,started_at) VALUES (?,?,?,?) RETURNING step_id`, step.SessionID, step.TaskID, params.Name, at).Scan(&step.StepID)
			if err != nil {
				return nil, err
			}
			return rpc.StepStartResult{StepIdentity: step.StepIdentity, StartedAt: time.UnixMicro(at).UTC().Format(time.RFC3339Nano)}, nil
		})
	}
}
