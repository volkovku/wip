package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ReopenTask(db *sql.DB, now func() time.Time) rpc.TaskWriter {
	return func(ctx context.Context, params rpc.TaskChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "task-reopen", "task-reopened", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			w, state, err := loadCurrentTask(ctx, tx, params.TaskStartParams)
			if err != nil {
				return nil, err
			}
			if w.view.paused {
				return nil, rpc.ErrSessionPaused
			}
			if state.Status != "closed" {
				return nil, rpc.ErrTaskOpen
			}
			scope.invocation = params.InvocationID
			scope.TaskID = &params.TaskID
			scope.actor = &params.Actor
			scope.reason = &params.Reason
			scope.revision = &w.view.Revision
			_, err = tx.ExecContext(ctx, "UPDATE tasks SET state='open' WHERE session_id=? AND task_id=?", params.SessionID, params.TaskID)
			return &rpc.TaskUpdate{StartResult: w.view.StartResult, TaskID: params.TaskID, Revision: w.view.Revision}, err
		})
	}
}

// A reopen starts a new attempt on the same revision. Earlier reports stay
// in history. A session check or final review must follow every reopened task.
func latestReopen(ctx context.Context, tx *sql.Tx, session string, task *int64) (int64, error) {
	var event int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce(max(event_id),0) FROM events
 WHERE session_id=? AND kind='task-reopened' AND (? IS NULL OR task_id=?)`, session, task, task).Scan(&event)
	return event, err
}
