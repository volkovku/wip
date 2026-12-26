package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStatus(db *sql.DB) func(context.Context, string) (rpc.SessionStatus, error) {
	return func(ctx context.Context, id string) (rpc.SessionStatus, error) {
		var status rpc.SessionStatus
		var started, activity int64
		var finished sql.NullInt64
		err := db.QueryRowContext(ctx, `SELECT session_id,project_id,issue_kind,issue_value,branch,working_tree,started_at,finished_at,last_activity_at
FROM sessions WHERE session_id=?`, id).Scan(&status.SessionID, &status.ProjectID, &status.Issue.Kind, &status.Issue.Value, &status.Branch, &status.WorkingTree, &started, &finished, &activity)
		if errors.Is(err, sql.ErrNoRows) {
			return rpc.SessionStatus{}, rpc.ErrSessionNotFound
		}
		if err != nil {
			return rpc.SessionStatus{}, err
		}
		status.Goal = rpc.Goal(status.Issue.Value)
		status.State = "open"
		status.StartedAt = time.UnixMicro(started).UTC().Format(time.RFC3339Nano)
		status.LastActivityAt = time.UnixMicro(activity).UTC().Format(time.RFC3339Nano)
		if finished.Valid {
			status.State = "finished"
			stamp := time.UnixMicro(finished.Int64).UTC().Format(time.RFC3339Nano)
			status.FinishedAt = &stamp
		}
		return status, nil
	}
}
