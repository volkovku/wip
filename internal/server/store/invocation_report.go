package store

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ReportRejection(db *sql.DB) rpc.RejectionWriter {
	return func(ctx context.Context, report rpc.ClientRejection) error {
		started, err := time.Parse(time.RFC3339Nano, report.StartedAt)
		if err != nil {
			return err
		}
		res, err := db.ExecContext(ctx, `INSERT INTO command_invocations(session_id,command,task_id,step_id,started_at,finished_at,duration_ms,origin,outcome,error_code,retrospective,after_finish)
 SELECT session_id,?,coalesce(?,(SELECT task_id FROM steps WHERE session_id=sessions.session_id AND step_id=?)),
 (SELECT step_id FROM steps WHERE session_id=sessions.session_id AND step_id=?),?,?,?,'client','rejected',?,?,finished_at IS NOT NULL
 FROM sessions WHERE session_id=?`, report.Command, report.TaskID, report.StepID, report.StepID, started.UnixMicro(), started.Add(time.Duration(report.DurationMS)*time.Millisecond).UnixMicro(), report.DurationMS, strconv.Itoa(report.ErrorCode), report.Retrospective, report.SessionID)
		if err != nil {
			return err
		}
		count, err := res.RowsAffected()
		if err == nil && count != 1 {
			return rpc.ErrSessionNotFound
		}
		return err
	}
}
