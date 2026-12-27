package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStatus(db *sql.DB) func(context.Context, string) (rpc.SessionStatus, error) {
	return func(ctx context.Context, id string) (rpc.SessionStatus, error) {
		var status rpc.SessionStatus
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return status, err
		}
		defer tx.Rollback()
		var started, activity int64
		var finished sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT session_id,project_id,issue_kind,issue_value,branch,working_tree,started_at,finished_at,last_activity_at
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
		w, err := readWorkflow(ctx, tx, id, 0)
		if err != nil {
			return status, err
		}
		next, err := w.recommend(ctx, tx)
		if err != nil {
			return status, err
		}
		if w.view.paused && !w.view.finished {
			status.State = "paused"
		}
		status.Workflow = rpc.Workflow{Revision: next.Revision, Approval: next.Approval, Stage: next.Action, Completed: next.Completed, Total: next.Total, Blocked: w.blocked, Reason: shortText(next.Reason), LatestReports: []json.RawMessage{}}
		return status, nil
	}
}
