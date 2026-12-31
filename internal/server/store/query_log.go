package store

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TrackQuery(db *sql.DB, now func() time.Time) rpc.QueryTracker {
	return func(ctx context.Context, session, command string, task *int64, actor *string, retrospective bool, started time.Time) (invocation rpc.Invocation, err error) {
		defer observeQuery(ctx, "tracking-start", &err)()
		var id int64
		step := rpc.InvocationStep(ctx)
		err = db.QueryRowContext(ctx, `INSERT INTO command_invocations(session_id,command,task_id,step_id,actor_id,retrospective,started_at,origin,outcome,after_finish)
SELECT session_id,?,
  coalesce(?,(SELECT task_id FROM steps WHERE session_id=sessions.session_id AND step_id=?)),
  (SELECT step_id FROM steps WHERE session_id=sessions.session_id AND step_id=?),
  ?,?,?,'server','running',finished_at IS NOT NULL
 FROM sessions WHERE session_id=? RETURNING invocation_id`, command, task, step, step, actor, retrospective, started.UnixMicro(), session).Scan(&id)
		if err == sql.ErrNoRows {
			return rpc.Invocation{}, rpc.ErrSessionNotFound
		}
		if err != nil {
			return rpc.Invocation{}, err
		}
		return rpc.Invocation{ID: id, Finish: func(ctx context.Context, rejection *rpc.Error, size int) (err error) {
			defer observeQuery(ctx, "tracking-finish", &err)()
			end := now()
			outcome := "succeeded"
			var code any
			if rejection != nil {
				outcome = "rejected"
				if rejection.Code == rpc.CodeInternalError {
					outcome = "failed"
				}
				code = strconv.Itoa(rejection.Code)
			}
			var bytes any
			if size >= 0 {
				bytes = size
			}
			res, err := db.ExecContext(ctx, `UPDATE command_invocations SET finished_at=?,duration_ms=?,outcome=?,error_code=?,response_bytes=? WHERE session_id=? AND invocation_id=? AND outcome='running'`, max(end.UnixMicro(), started.UnixMicro()), max(0, end.Sub(started).Milliseconds()), outcome, code, bytes, session, id)
			if err == nil {
				var count int64
				count, err = res.RowsAffected()
				if err == nil && count != 1 {
					// A confirmed session deletion can remove an in-flight call.
					return rpc.ErrSessionNotFound
				}
			}
			return err
		}}, nil
	}
}

func completeInvocation(ctx context.Context, tx *sql.Tx, session string, invocation int64, task, step any, started, end time.Time, size int) error {
	var updated int64
	return tx.QueryRowContext(ctx, `UPDATE command_invocations SET task_id=?,step_id=?,finished_at=?,duration_ms=?,outcome='succeeded',response_bytes=? WHERE session_id=? AND invocation_id=? AND outcome='running' RETURNING invocation_id`, task, step, max(end.UnixMicro(), started.UnixMicro()), max(0, end.Sub(started).Milliseconds()), size, session, invocation).Scan(&updated)
}
