package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func UnblockTask(db *sql.DB, now func() time.Time) rpc.TaskWriter {
	return changeTask(db, now, "task-unblock", "task-unblocked", func(ctx context.Context, tx *sql.Tx, params rpc.TaskChange, state taskState, scope *transitionScope) error {
		if state.blockReason == nil {
			return rpc.ErrNotBlocked
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM task_blocks WHERE session_id=? AND task_id=?", params.SessionID, params.TaskID)
		return err
	})
}
