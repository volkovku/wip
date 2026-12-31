package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
)

// A marker reserves a retired task ID. Its steps are independent of
// implementation claims and can only start for the recommended work.
func startReviewStep(ctx context.Context, tx *sql.Tx, scope *transitionScope, at int64, p rpc.StepStartParams) (rpc.StepStartResult, error) {
	var result rpc.StepStartResult
	w, err := readWorkflow(ctx, tx, scope.SessionID, 0)
	if err != nil {
		return result, err
	}
	next, err := w.present(ctx, tx)
	if err != nil {
		return result, err
	}
	if !reviewReady(next, *p.ReviewTask) || w.draft != nil {
		return result, fmt.Errorf("%w. The review task is unavailable. See session-next", rpc.ErrSessionPending)
	}
	for _, task := range w.tasks {
		if task.TaskID != *p.ReviewTask {
			continue
		}
		actor := "review"
		if task.Finding != 0 {
			actor = "tdd"
		}
		if task.Status != "open" || p.Actor != actor || p.Name != task.Summary {
			return result, fmt.Errorf("%w. Check the review task name, actor and status", rpc.ErrSessionPending)
		}
		scope.TaskID = p.ReviewTask
		scope.actor = &p.Actor
		scope.revision = &w.view.Revision
		// Bind the round to the source present at the start, even if a single
		// check is replaced and the resulting workflow still says "review".
		if task.Finding == 0 {
			scope.activity, err = json.Marshal(w.roundSource(next))
			if err != nil {
				return result, err
			}
		}
		return insertStep(ctx, tx, scope, at, p.Name)
	}
	return result, rpc.ErrTaskNotFound
}

type roundSource struct {
	*rpc.Source
	RequestID int64 `json:"request_id,omitempty"`
}

// An early request identifies its own source before the first session
// checkpoint. A replacement for the same source still has a distinct ID.
func (w workflow) roundSource(next rpc.SessionNext) roundSource {
	if next.Action == "task-review" {
		for _, task := range w.tasks {
			if task.TaskID == *next.TaskID && task.review != nil {
				request := task.review
				return roundSource{Source: &rpc.Source{Revision: request.Report.SourceRevision, Digest: request.Report.SourceDigest}, RequestID: request.EventID}
			}
		}
	}
	return roundSource{Source: w.source}
}

func reviewReady(next rpc.SessionNext, id int64) bool {
	return next.ReviewTaskID == id && (next.Action == "correct" || next.Action == "review" || next.Action == "task-review" && next.Actor == "reviewer")
}

// Reports retain their original scope. The paired step-finished event
// identifies the marker and shares the report's invocation and timestamp.
func finishReviewStep(ctx context.Context, tx *sql.Tx, scope *transitionScope, at, review, finding, target int64, outcome string) error {
	tasks, err := reviewTasks(ctx, tx, planView{PlanRevision: rpc.PlanRevision{StartResult: rpc.StartResult{SessionID: scope.SessionID}, Revision: *scope.revision}})
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if !task.ReviewTask || task.Status == "closed" || task.ReviewID != review || task.Finding != finding || task.ReviewTarget != target {
			continue
		}
		if task.Status != "active" {
			if task.Finding == 0 && task.ReviewAttempt != nil {
				return fmt.Errorf("%w. Start a fresh review attempt before submitting this decision", rpc.ErrSessionPending)
			}
			continue
		}
		_, draft, err := loadWorkflowPlan(ctx, tx, scope.SessionID)
		if err != nil {
			return err
		}
		var blocker bool
		if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT json_extract(report,'$.blocker') FROM checkpoints WHERE session_id=? AND revision=? ORDER BY event_id DESC LIMIT 1),'')<>''`, scope.SessionID, scope.revision).Scan(&blocker); err != nil {
			return err
		}
		if draft != nil || blocker {
			return fmt.Errorf("%w. Resolve the draft or blocker before completing the review", rpc.ErrSessionPending)
		}
		_, err = tx.ExecContext(ctx, "UPDATE steps SET finished_at=?,outcome=? WHERE session_id=? AND step_id=? AND finished_at IS NULL", at, outcome, scope.SessionID, task.ReviewAttempt.StepID)
		if err != nil {
			return err
		}
		scope.finishedReview = &task
		return nil
	}
	return nil
}

// An invalidating transition can make an outstanding round obsolete. Release
// its step in the same transaction, preserving the original revision and actor.
func interruptStaleReview(ctx context.Context, tx *sql.Tx, scope *transitionScope, at, invocation int64, kind string) error {
	switch kind {
	case "task-reopened", "task-review", "session-verify", "checkpoint-set", "plan-approved", "session-resumed", "plan-discarded":
	default:
		return nil
	}
	var task, step, revision, started int64
	var actor string
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT s.task_id,s.step_id,e.revision,e.actor_id,e.event_id,a.report
 FROM steps s JOIN events e USING(session_id,step_id)
 LEFT JOIN review_activity a ON a.event_id=e.event_id
 WHERE s.session_id=? AND s.finished_at IS NULL AND e.kind='step-started'
 AND EXISTS(SELECT 1 FROM events m WHERE m.session_id=s.session_id AND m.task_id=s.task_id AND m.kind='review-task-added')`, scope.SessionID).Scan(&task, &step, &revision, &actor, &started, &raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	w, err := readWorkflow(ctx, tx, scope.SessionID, 0)
	if err != nil {
		return err
	}
	if w.view.Revision == revision {
		// Holds suspend work. Re-evaluate the underlying eligibility so a
		// reopened target or changed source still retires its obsolete step.
		w.view.paused = false
		w.checkpointBlocker = ""
		next, err := w.present(ctx, tx)
		if err != nil {
			return err
		}

		if reviewReady(next, task) {
			if next.Action == "correct" {
				return nil
			}
			var source roundSource
			if raw != nil {
				if err := json.Unmarshal(raw, &source); err != nil {
					return err
				}
			}
			current := w.roundSource(next)
			sameSource := source.Source == nil && current.Source == nil || source.Source != nil && current.Source != nil && *source.Source == *current.Source
			if sameSource && source.RequestID == current.RequestID && w.sourceBoundary < started {
				return nil
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE steps SET outcome='interrupted',finished_at=?,finish_observed=1 WHERE session_id=? AND step_id=? AND finished_at IS NULL`, at, scope.SessionID, step); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES(?,?,?,?,?,?,'step-finished',?)`, scope.SessionID, task, step, actor, invocation, at, revision)
	return err
}
