package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func addTestingTask(ctx context.Context, tx *sql.Tx, scope *transitionScope, p rpc.PlanEdit) (rpc.EditResult, error) {
	var result rpc.EditResult
	w, err := readWorkflow(ctx, tx, p.SessionID, 0)
	if err != nil {
		return result, err
	}
	next, err := w.recommend(ctx, tx)
	if err != nil {
		return result, err
	}
	if next.Action != "verify" || w.draft != nil || w.source == nil || w.reviewEvent != p.ReviewID || w.finalFindings.reviewID != p.ReviewID || w.testing != nil {
		return result, fmt.Errorf("%w. No repeat testing available for review #%d. See session-next", rpc.ErrSessionPending, p.ReviewID)
	}
	// Revision changes retire markers but do not reset session numbering.
	var round int64
	err = tx.QueryRowContext(ctx, `SELECT coalesce(max(json_extract(a.report,'$.round')),1)+1
 FROM events e JOIN review_activity a USING(event_id)
 WHERE e.session_id=? AND e.kind='testing-task-added'`, p.SessionID).Scan(&round)
	if err != nil {
		return result, err
	}
	result.PlanRevision = w.view.PlanRevision
	result.TestingTask = true
	result.ReviewID = p.ReviewID
	result.Testing = &rpc.TestingRound{Round: round, ReviewID: p.ReviewID, Source: *w.source}
	result.Summary = result.Testing.Summary()
	result.TaskID, err = nextTaskID(ctx, tx, p.SessionID)
	if err != nil {
		return result, err
	}
	if err := reserveMarker(ctx, tx, p.SessionID, result.TaskID); err != nil {
		return result, err
	}
	scope.TaskID = &result.TaskID
	scope.revision = &result.Revision
	scope.activity, err = json.Marshal(result.Testing)
	return result, err
}

func startTestingStep(ctx context.Context, tx *sql.Tx, scope *transitionScope, at int64, p rpc.StepStartParams) (rpc.StepStartResult, error) {
	w, err := readWorkflow(ctx, tx, scope.SessionID, 0)
	if err != nil {
		return rpc.StepStartResult{}, err
	}
	next, err := w.recommend(ctx, tx)
	if err != nil {
		return rpc.StepStartResult{}, err
	}
	if next.Action != "step-start" || next.TestingTask == nil || next.TestingTask.TaskID != *p.TestingTask || next.TestingTask.Summary != p.Name {
		return rpc.StepStartResult{}, fmt.Errorf("%w. Check the testing task ID, name and availability", rpc.ErrSessionPending)
	}
	scope.TaskID = p.TestingTask
	scope.actor = &p.Actor
	scope.revision = &w.view.Revision
	return insertStep(ctx, tx, scope, at, p.Name)
}

func (w workflow) recommendTesting(next *rpc.SessionNext, checks rpc.ContextChecks) bool {
	if w.testing == nil || w.testing.Status == "closed" {
		return false
	}
	task := w.testing
	next.TestingTask = &task.TaskSummary
	if w.draft != nil {
		next.Action = "draft-decision"
		next.Actor = "owner"
		next.Reason = fmt.Sprintf("Resolve draft revision %d before testing", w.draft.Revision)
		return true
	}
	next.Actor = "tdd"
	if task.Status == "open" {
		next.Action = "step-start"
		next.Reason = fmt.Sprintf("Run step-start %q --testing-task %d --actor tdd", task.Summary, task.TaskID)
	} else if checks.Pending == 0 {
		next.Action = "step-finish"
		next.Reason = fmt.Sprintf("Run step-finish %d --outcome succeeded for %s", task.Testing.Attempt.StepID, task.Summary)
	} else {
		next.Action = "verify"
		next.Reason = fmt.Sprintf("Run %s. Report %q with testing_step_id %d", task.Summary, excerpt(checks.First.Name, 256), task.Testing.Attempt.StepID)
	}
	return true
}

var errTestingReporter = errors.New("repeat testing requires reporter tdd")

func (w workflow) validateTestingReport(report rpc.CheckReport) error {
	if w.testing == nil && report.TestingStepID == 0 {
		return nil
	}
	if w.testing != nil && w.testing.Status == "closed" && report.Outcome == "invalidated" && report.TestingStepID == 0 {
		if report.SourceRevision == nil || report.SourceDigest == nil || *report.SourceRevision != w.source.Revision || *report.SourceDigest != w.source.Digest {
			return rpc.ErrSourceConflict
		}
		return nil
	}
	if w.testing == nil || w.testing.Status != "active" || w.testing.Testing.Attempt.StepID != report.TestingStepID || w.view.paused || w.draft != nil || w.checkpointBlocker != "" {
		return fmt.Errorf("%w. Report the active testing_step_id for repeat testing", rpc.ErrSessionPending)
	}
	if report.SourceRevision == nil || report.SourceDigest == nil || *report.SourceRevision != w.source.Revision || *report.SourceDigest != w.source.Digest {
		return rpc.ErrSourceConflict
	}
	if report.Reporter != "tdd" {
		return fmt.Errorf("%w. %w", rpc.ErrSessionPending, errTestingReporter)
	}
	return nil
}

// Invalidation of the tested source ends its ownership in the same write.
// The original review and all attempts remain available in history.
func supersedeTesting(ctx context.Context, tx *sql.Tx, session string, at, invocation int64, kind string) error {
	switch kind {
	case "checkpoint-set", "task-reopened", "plan-approved", "correction-check":
	default:
		return nil
	}
	var task, revision, registered int64
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT e.task_id,e.revision,e.event_id,a.report FROM events e JOIN review_activity a USING(event_id)
 WHERE e.session_id=? AND e.kind='testing-task-added'
 AND NOT EXISTS(SELECT 1 FROM events later WHERE later.session_id=e.session_id AND later.task_id=e.task_id AND later.kind='testing-task-superseded')
 ORDER BY e.event_id DESC LIMIT 1`, session).Scan(&task, &revision, &registered, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var round rpc.TestingRound
	if err := json.Unmarshal(raw, &round); err != nil {
		return err
	}
	view, _, err := loadWorkflowPlan(ctx, tx, session)
	if err != nil {
		return err
	}
	if view.Revision == revision && kind != "task-reopened" {
		source, boundary, err := sourceRun(ctx, tx, session, revision, nil)
		if err != nil {
			return err
		}
		if source != nil && *source == round.Source && boundary < registered {
			return nil
		}
	}
	var step int64
	err = tx.QueryRowContext(ctx, `UPDATE steps SET outcome='interrupted',finished_at=?,finish_observed=1
 WHERE session_id=? AND task_id=? AND finished_at IS NULL RETURNING step_id`, at, session, task).Scan(&step)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES(?,?,?,'tdd',?,?,'step-finished',?)`, session, task, step, invocation, at, revision); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,invocation_id,recorded_at,kind,revision)
 VALUES(?,?,?,?,'testing-task-superseded',?)`, session, task, invocation, at, revision)
	return err
}

func checkTestingFinish(ctx context.Context, tx *sql.Tx, step *transitionScope) error {
	w, err := readWorkflow(ctx, tx, step.SessionID, 0)
	if err != nil {
		return err
	}
	if w.testing == nil || w.testing.TaskID != *step.TaskID || w.testing.Testing.Attempt == nil || w.testing.Testing.Attempt.StepID != step.StepID || w.view.paused || w.draft != nil || w.checkpointBlocker != "" {
		return fmt.Errorf("%w. Testing attempt is stale or suspended", rpc.ErrSessionPending)
	}
	var hold rpc.SessionNext
	if w.recommendTaskReview(&hold) {
		return fmt.Errorf("%w. %s", rpc.ErrSessionPending, hold.Reason)
	}
	checks, err := w.sessionChecks(ctx, tx)
	if err != nil {
		return err
	}
	if checks.Pending != 0 {
		return fmt.Errorf("%w. Complete all required checks for %s", rpc.ErrSessionPending, w.testing.Summary)
	}
	return nil
}

func (w workflow) testingAttempts(ctx context.Context, tx *sql.Tx) (map[int64][]rpc.ReviewAttempt, error) {
	attempts := map[int64][]rpc.ReviewAttempt{}
	for _, marker := range w.markers {
		if marker.Testing != nil {
			attempts[marker.TaskID] = nil
		}
	}
	if len(attempts) == 0 {
		return attempts, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.task_id,s.step_id,e.actor_id,s.started_at,s.finished_at,coalesce(s.outcome,'')
 FROM steps s JOIN events e USING(session_id,step_id)
 WHERE s.session_id=? AND e.revision=? AND e.kind='step-started'
 AND EXISTS(SELECT 1 FROM events m WHERE m.session_id=s.session_id AND m.task_id=s.task_id AND m.kind='testing-task-added')
 ORDER BY s.step_id`, w.view.SessionID, w.view.Revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var size rpc.ExportBudget
	for rows.Next() {
		var task, started int64
		var finished sql.NullInt64
		var attempt rpc.ReviewAttempt
		if err := rows.Scan(&task, &attempt.StepID, &attempt.Actor, &started, &finished, &attempt.Outcome); err != nil {
			return nil, err
		}
		attempt.StartedAt = time.UnixMicro(started).UTC().Format(time.RFC3339Nano)
		if finished.Valid {
			attempt.FinishedAt = time.UnixMicro(finished.Int64).UTC().Format(time.RFC3339Nano)
		}
		if err := size.Add(attempt); err != nil {
			return nil, err
		}
		attempts[task] = append(attempts[task], attempt)
	}
	return attempts, rows.Err()
}
