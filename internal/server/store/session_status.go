package store

import (
	"context"
	"database/sql"

	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStatus(db *sql.DB) func(context.Context, string) (rpc.SessionStatus, error) {
	return func(ctx context.Context, id string) (result rpc.SessionStatus, err error) {
		defer observeQuery(ctx, "read", &err)()
		// ReadOnly selects deferred BEGIN with this driver's immediate write mode.
		tx, err := beginQueryTransaction(ctx, db, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return rpc.SessionStatus{}, err
		}
		defer tx.Rollback()
		status, _, _, err := readStatus(ctx, tx, id)
		return status, err
	}
}

func readStatus(ctx context.Context, tx *sql.Tx, id string) (rpc.SessionStatus, workflow, rpc.SessionNext, error) {
	var status rpc.SessionStatus
	var started, activity int64
	var finished sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT session_id,project_id,issue_kind,issue_value,branch,working_tree,started_at,finished_at,last_activity_at
FROM sessions WHERE session_id=?`, id).Scan(&status.SessionID, &status.ProjectID, &status.Issue.Kind, &status.Issue.Value, &status.Branch, &status.WorkingTree, &started, &finished, &activity)
	if errors.Is(err, sql.ErrNoRows) {
		err = rpc.ErrSessionNotFound
	}
	if err != nil {
		return status, workflow{}, rpc.SessionNext{}, err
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
		return status, w, rpc.SessionNext{}, err
	}
	next, err := w.present(ctx, tx)
	if err != nil {
		return status, w, next, err
	}
	if err := w.attachWork(ctx, tx); err != nil {
		return status, w, next, err
	}
	for _, clock := range w.clocks.clocks {
		if clock.recorded {
			status.Work = w.clocks.sessionWork(w.view.finished)
			break
		}
	}
	if w.view.paused && !w.view.finished {
		status.State = "paused"
	}
	status.Workflow = rpc.Workflow{Revision: next.Revision, Approval: next.Approval, Stage: next.Action, Completed: next.Completed, Total: next.Total, Blocked: w.blocked, Reason: shortText(next.Reason), LatestReports: []rpc.CheckSummary{}}
	status.Workflow.Draft = next.Draft
	status.Workflow.ReviewTaskID = next.ReviewTaskID
	status.Workflow.DeliveryTask = next.DeliveryTask
	status.Workflow.TestingTask = compactTestingTask(next.TestingTask, "testing_task.testing", &status.Workflow.Truncated)
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(event_id),0) FROM checkpoints WHERE session_id=?", id).Scan(&status.Workflow.CheckpointEventID); err != nil {
		return status, w, next, err
	}
	if err := status.Workflow.FitReports(w.reports); err != nil {
		return status, w, next, err
	}
	return status, w, next, nil
}
