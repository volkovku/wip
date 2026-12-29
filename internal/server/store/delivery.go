package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// A clean review reserves two task IDs in the same transaction. The usual
// named steps provide attempts; only reserved IDs count toward delivery.
func addDelivery(ctx context.Context, tx *sql.Tx, review *rpc.ReviewResult) error {
	for _, summary := range []string{"Apply changes", "Destination testing"} {
		id, err := nextTaskID(ctx, tx, review.SessionID)
		if err != nil {
			return err
		}
		if err := reserveMarker(ctx, tx, review.SessionID, id); err != nil {
			return err
		}
		var event int64
		err = tx.QueryRowContext(ctx, `INSERT INTO events(session_id,invocation_id,recorded_at,revision,task_id,kind)
 SELECT session_id,invocation_id,recorded_at,revision,?,'delivery-task-added' FROM events WHERE event_id=?
 RETURNING event_id`, id, review.EventID).Scan(&event)
		if err != nil {
			return err
		}
		entry, err := json.Marshal(reviewEntry{ReviewID: review.EventID, Summary: summary})
		if err != nil {
			return err
		}
		record := &rpc.ReviewActivityResult{StartResult: review.StartResult, Revision: review.Revision, TaskID: &id}
		if err := saveActivity(ctx, tx, record, entry, event); err != nil {
			return err
		}
	}
	return nil
}

func deliveryTasks(ctx context.Context, tx *sql.Tx, view planView, review int64, destination string, clocks *taskClocks) ([]taskState, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.task_id, json_extract(a.report,'$.summary'),s.step_id,coalesce(e.actor_id,''),coalesce(s.outcome,''),s.started_at,s.finished_at,
 (SELECT max(event_id) FROM events WHERE session_id=a.session_id AND task_id=a.task_id)
 FROM review_activity a JOIN events d USING(event_id)
 LEFT JOIN steps s ON s.step_id=(SELECT max(step_id) FROM steps WHERE session_id=a.session_id AND task_id=a.task_id)
 LEFT JOIN events e ON e.step_id=s.step_id AND e.kind='step-started'
 WHERE a.session_id=? AND a.revision=? AND d.kind='delivery-task-added' AND json_extract(a.report,'$.review_id')=?
 ORDER BY a.event_id`, view.SessionID, view.Revision, review)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []taskState
	for rows.Next() {
		var task taskState
		var started, finished sql.NullInt64
		d := &rpc.Delivery{ReviewID: review, Destination: destination}
		task.Delivery = d
		if err := rows.Scan(&task.TaskID, &task.Summary, &task.stepID, &task.holder, &d.Outcome, &started, &finished, &task.version); err != nil {
			return nil, err
		}
		d.ElapsedUS, _, _ = clocks.clock(task.TaskID).elapsed(clocks.global, false)
		d.StepID = task.stepID.Int64
		d.Actor = task.holder
		if started.Valid {
			d.StartedAt = time.UnixMicro(started.Int64).UTC().Format(time.RFC3339Nano)
		}
		if finished.Valid {
			d.FinishedAt = time.UnixMicro(finished.Int64).UTC().Format(time.RFC3339Nano)
			task.stepID.Valid = false
		}
		task.Status = "open"
		task.unmet = []int64{}
		switch {
		case d.Outcome == "succeeded":
			task.Status = "closed"
		case task.stepID.Valid:
			task.Status = "active"
		case len(tasks) > 0 && tasks[0].Status != "closed":
			task.Status = "blocked"
			task.unmet = []int64{tasks[0].TaskID}
		}
		task.Work = clocks.clock(task.TaskID).work(task.Status, clocks.global)
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (w workflow) checkDeliveryReview(ctx context.Context, tx *sql.Tx, report *rpc.ReviewReport) error {
	if report.Delivery != "" && (report.Decision != "approved" || len(report.Findings) != 0 || report.SourceRevision == nil || w.draft != nil || w.checkpointBlocker != "") {
		return fmt.Errorf("%w. Worktree delivery requires a clean source-bound review without a draft or blocker", rpc.ErrSessionPending)
	}
	if len(w.delivery) > 0 {
		for _, task := range w.delivery {
			if task.Status == "active" {
				return fmt.Errorf("%w. Run step-finish %d before reviewing again", rpc.ErrSessionPending, task.stepID.Int64)
			}
		}
		return fmt.Errorf("%w. Worktree delivery already recorded for the current review", rpc.ErrSessionPending)
	}
	var required, active bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE session_id=?1 AND kind='delivery-task-added'),
 EXISTS(SELECT 1 FROM events e JOIN steps s USING(session_id,task_id)
 WHERE e.session_id=?1 AND e.kind='delivery-task-added' AND s.finished_at IS NULL)`, w.view.SessionID).Scan(&required, &active)
	if err != nil {
		return err
	}
	if active {
		return fmt.Errorf("%w. Finish the open delivery step before reviewing again", rpc.ErrSessionPending)
	}
	if required && report.Decision == "approved" && report.Delivery == "" {
		return fmt.Errorf("%w. Supply --delivery for the new approval", rpc.ErrSessionPending)
	}
	return nil
}

func (w workflow) recommendDelivery(next *rpc.SessionNext) bool {
	for _, task := range w.delivery {
		if task.Status == "closed" {
			continue
		}
		next.DeliveryTask = &task.TaskSummary
		next.Action = "step-start"
		next.Reason = fmt.Sprintf("Run step-start %q --delivery-task %d --actor <actor>", task.Summary, task.TaskID)
		if task.Status == "active" {
			next.Action = "step-finish"
			next.Actor = task.holder
			next.Reason = fmt.Sprintf("Run step-finish %d for %s", task.stepID.Int64, task.Summary)
		}
		return true
	}
	return false
}

func startDelivery(ctx context.Context, tx *sql.Tx, step *transitionScope, at int64, params rpc.StepStartParams) (rpc.StepStartResult, error) {
	var result rpc.StepStartResult
	w, err := readWorkflow(ctx, tx, step.SessionID, 0)
	if err != nil {
		return result, err
	}
	var selected *taskState
	for i := range w.delivery {
		if w.delivery[i].TaskID == *params.DeliveryTask {
			selected = &w.delivery[i]
		}
	}
	if selected == nil || selected.Summary != params.Name {
		return result, fmt.Errorf("%w. The delivery task is stale or invalid. See session-next", rpc.ErrSessionPending)
	}
	next, err := w.recommend(ctx, tx)
	if err != nil {
		return result, err
	}
	if selected.Status == "closed" && next.Action == "session-finish" {
		return result, fmt.Errorf("%w. This delivery task is already complete", rpc.ErrSessionPending)
	}
	if next.Action != "step-start" || selected.Status != "open" {
		return result, fmt.Errorf("%w. %s", rpc.ErrSessionPending, next.Reason)
	}
	step.TaskID = params.DeliveryTask
	step.actor = &params.Actor
	step.revision = &w.view.Revision
	return insertStep(ctx, tx, step, at, params.Name)
}

// A stale attempt can be released with a non-success outcome, but can never
// establish delivery for a different source or review.
func checkDeliveryFinish(ctx context.Context, tx *sql.Tx, step *transitionScope) error {
	var delivery bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM events WHERE session_id=? AND task_id=? AND kind='delivery-task-added')", step.SessionID, step.TaskID).Scan(&delivery)
	if err != nil || !delivery {
		return err
	}
	w, err := readWorkflow(ctx, tx, step.SessionID, 0)
	if err != nil {
		return err
	}
	for _, task := range w.delivery {
		if task.TaskID == *step.TaskID && task.Delivery.StepID == step.StepID {
			next, err := w.recommend(ctx, tx)
			if err != nil {
				return err
			}
			if next.Action == "step-start" || next.Action == "session-finish" || next.Action == "step-finish" {
				return nil
			}
		}
	}
	return fmt.Errorf("%w. Stale delivery attempt. Finish as interrupted", rpc.ErrStaleReview)
}
