package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func HandoffTask(db *sql.DB, now func() time.Time) rpc.TaskWriter {
	return changeTask(db, now, "task-handoff", "task-handoff", func(ctx context.Context, tx *sql.Tx, params rpc.TaskChange, state taskState, scope *transitionScope) error {
		report := params.Report
		values := []any{params.SessionID, params.TaskID, report.Reporter}
		for _, items := range [][]string{report.Done, report.Remaining, report.Decisions, report.Uncertainties} {
			raw, err := json.Marshal(items)
			if err != nil {
				return err
			}
			values = append(values, string(raw))
		}
		return tx.QueryRowContext(ctx, `INSERT INTO task_handoffs(session_id,task_id,reporter,done,remaining,decisions,uncertainties) VALUES (?,?,?,?,?,?,?) RETURNING handoff_id`, values...).Scan(&scope.handoffID)
	})
}
