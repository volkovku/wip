package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type Invocation = rpc.CommandCall
type InvocationTotals = rpc.CommandTotals
type InvocationLog = rpc.CommandLog

// ReadInvocations lists calls for one session, optionally limited to a task
// and invocation IDs strictly below before. Both filters apply to all totals.
func ReadInvocations(ctx context.Context, db *sql.DB, session string, task, before *int64) (InvocationLog, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return InvocationLog{}, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE session_id=?)", session).Scan(&exists); err != nil {
		return InvocationLog{}, err
	}
	if !exists {
		return InvocationLog{}, rpc.ErrSessionNotFound
	}
	return readInvocations(ctx, tx, session, task, before)
}

func readInvocations(ctx context.Context, tx *sql.Tx, session string, task, before *int64) (InvocationLog, error) {
	rows, err := tx.QueryContext(ctx, `SELECT invocation_id, command, coalesce(actor_id,''), task_id, step_id, started_at, finished_at, duration_ms, origin, outcome, coalesce(error_code,''), response_bytes, retrospective, after_finish
 FROM command_invocations WHERE session_id=? AND (? IS NULL OR task_id=?) AND (? IS NULL OR invocation_id<?) ORDER BY invocation_id`, session, task, task, before, before)
	if err != nil {
		return InvocationLog{}, err
	}
	defer rows.Close()
	log := InvocationLog{Rows: []Invocation{}}
	for rows.Next() {
		var call Invocation
		var start int64
		var finish sql.NullInt64
		if err := rows.Scan(&call.ID, &call.Command, &call.Actor, &call.TaskID, &call.StepID, &start, &finish, &call.DurationMS, &call.Origin, &call.Outcome, &call.ErrorCode, &call.ResponseBytes, &call.Retrospective, &call.AfterFinish); err != nil {
			return InvocationLog{}, err
		}
		call.Started = time.UnixMicro(start).UTC().Format(time.RFC3339Nano)
		if finish.Valid {
			call.Finished = time.UnixMicro(finish.Int64).UTC().Format(time.RFC3339Nano)
		}
		log.Add(call)
	}
	return log, rows.Err()
}
