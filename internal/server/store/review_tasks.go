package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// Review work is an annotation of an existing decision or request. It must
// never acquire an implementation claim or participate in a plan revision.
type reviewEntry struct {
	Target   int64  `json:"target,omitempty"`
	Summary  string `json:"summary"`
	Details  string `json:"details,omitempty"`
	ReviewID int64  `json:"review_id,omitempty"`
	Finding  int64  `json:"finding,omitempty"`
}

const reviewTasksExistSQL = `EXISTS(SELECT 1 FROM events WHERE session_id=?1 AND revision=?2 AND kind IN ('review-task-added','delivery-task-added','testing-task-added'))`

func (view planView) hasReviewTasks(ctx context.Context, tx *sql.Tx) (bool, error) {
	var marked bool
	err := tx.QueryRowContext(ctx, "SELECT "+reviewTasksExistSQL, view.SessionID, view.Revision).Scan(&marked)
	return marked, err
}

// Keep source-free reports readable for earlier workflows. Choosing review
// tasks opts this revision into source-bound decisions and explicit findings.
func validateReviewDecision(ctx context.Context, tx *sql.Tx, view planView, decision string, findings []string, hasSource bool) error {
	if hasSource && (decision != "approved" || len(findings) == 0) {
		return nil
	}
	marked, err := view.hasReviewTasks(ctx, tx)
	if err != nil || !marked {
		return err
	}
	if !hasSource {
		return fmt.Errorf("%w. Supply source_revision and source_digest for this review", rpc.ErrSessionPending)
	}
	return fmt.Errorf("%w. Approval requires empty findings. Use changes_requested to report issues", rpc.ErrSessionPending)
}

func addReviewTask(ctx context.Context, tx *sql.Tx, scope *transitionScope, p rpc.PlanEdit) (rpc.EditResult, error) {
	var result rpc.EditResult
	w, err := readWorkflow(ctx, tx, p.SessionID, 0)
	if err != nil {
		return result, err
	}
	if w.view.Approval != "approved" {
		return result, rpc.ErrApprovalRequired
	}
	if w.view.paused {
		return result, rpc.ErrSessionPaused
	}
	next, err := w.recommend(ctx, tx)
	if err != nil {
		return result, err
	}
	entry := reviewEntry{Summary: strings.TrimSpace(*p.Summary)}
	if p.Details != nil {
		entry.Details = normalizeBody(*p.Details)
	}
	tasks := w.markers
	if p.Finding != 0 {
		if err := validateFinding(next, tasks, p.ReviewID, p.Finding); err != nil {
			return result, err
		}
		entry.ReviewID, entry.Finding = p.ReviewID, p.Finding
		result.ReviewID, result.Finding = p.ReviewID, p.Finding
		for _, task := range w.tasks {
			if task.corrections.reviewID == p.ReviewID {
				entry.Target = task.TaskID
				break
			}
		}
	} else {
		if next.Action == "task-review" && next.Actor == "reviewer" {
			entry.Target = *next.TaskID
		}
		for _, task := range tasks {
			if task.ReviewTask && task.Finding == 0 && (task.Status != "closed" && task.ReviewTarget == entry.Target || task.Summary == entry.Summary) {
				return result, fmt.Errorf("%w. Review task #%d already exists", rpc.ErrSessionPending, task.TaskID)
			}
		}
		if next.Action != "review" && entry.Target == 0 {
			return result, fmt.Errorf("%w. No review to record. See session-next", rpc.ErrSessionPending)
		}
	}
	result.TaskID, err = nextTaskID(ctx, tx, p.SessionID)
	if err != nil {
		return result, err
	}
	result.PlanRevision = w.view.PlanRevision
	result.ReviewTask = true
	if err := reserveMarker(ctx, tx, p.SessionID, result.TaskID); err != nil {
		return result, err
	}
	scope.TaskID = &result.TaskID
	scope.revision = &result.Revision
	scope.activity, err = json.Marshal(entry)
	return result, err
}

// Reserve the identifier permanently. Only reports, never the tasks table,
// determine the progress of work outside the plan.
func reserveMarker(ctx context.Context, tx *sql.Tx, session string, task int64) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO tasks(session_id,task_id,state) VALUES (?,?,'closed')", session, task); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO retired_tasks(session_id,task_id) VALUES (?,?)", session, task)
	return err
}

// Only an existing correction batch can supply a fix. Its order may differ
// from the original finding numbers. A skipped, already passed item needs
// no retroactive task.
func validateFinding(next rpc.SessionNext, tasks []taskState, review, finding int64) error {
	added := map[int64]int64{}
	for _, t := range tasks {
		if t.ReviewID == review && t.Finding != 0 {
			added[t.Finding] = t.TaskID
		}
	}
	if id := added[finding]; id != 0 {
		return fmt.Errorf("%w. Review task #%d already exists", rpc.ErrSessionPending, id)
	}
	for _, item := range next.Corrections {
		if item.ReviewID != review || added[item.Finding] != 0 || item.Latest != nil && item.Latest.Outcome == "passed" {
			continue
		}
		if item.Finding == finding {
			return nil
		}
		break
	}
	return rpc.ErrInvalidCorrection
}

func reviewTasks(ctx context.Context, tx *sql.Tx, view planView) ([]taskState, error) {
	rows, err := tx.QueryContext(ctx, `SELECT e.event_id,e.kind,coalesce(e.task_id,0),
 CASE WHEN e.kind IN ('review-task-added','testing-task-added') THEN a.report END,
 coalesce(json_extract(a.report,'$.review_id'),0),coalesce(json_extract(a.report,'$.finding'),0),
 coalesce(json_extract(a.report,'$.outcome'),''),coalesce(json_extract(a.report,'$.target'),0),
 s.step_id, coalesce(start.actor_id,''),s.started_at,s.finished_at,coalesce(s.outcome,''),coalesce(finish.event_id,start.event_id,0)
 FROM events e LEFT JOIN review_activity a USING(event_id)
 LEFT JOIN steps s ON e.kind IN ('review-task-added','testing-task-added') AND s.step_id=(SELECT max(step_id) FROM steps WHERE session_id=e.session_id AND task_id=e.task_id)
 LEFT JOIN events start ON start.step_id=s.step_id AND start.kind='step-started'
 LEFT JOIN events finish ON finish.step_id=s.step_id AND finish.kind='step-finished'
 WHERE e.session_id=? AND e.revision=? AND (e.kind IN ('review-task-added','testing-task-added','testing-task-superseded','session-review','correction-check','task-reopened')
 OR e.kind='task-review' AND json_extract(a.report,'$.decision') IS NOT NULL)
 ORDER BY e.event_id`, view.SessionID, view.Revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []taskState
	pending := map[[2]int64]int{}
	testing := map[int64]int{}
	for rows.Next() {
		var t taskState
		var raw []byte
		var kind, outcome string
		var step, started, finished sql.NullInt64
		var version int64
		var attempt rpc.ReviewAttempt
		if err := rows.Scan(&t.version, &kind, &t.TaskID, &raw, &t.ReviewID, &t.Finding, &outcome, &t.ReviewTarget, &step, &attempt.Actor, &started, &finished, &attempt.Outcome, &version); err != nil {
			return nil, err
		}
		if kind == "testing-task-superseded" {
			marker := &tasks[testing[t.TaskID]]
			marker.Testing.Superseded = true
			marker.Status = "closed"
			marker.version = t.version
			continue
		}
		if kind == "testing-task-added" {
			testing[t.TaskID] = len(tasks)
			if err := json.Unmarshal(raw, &t.Testing); err != nil {
				return nil, err
			}
			t.ReviewID = 0
			t.Summary = t.Testing.Summary()
			t.unmet = []int64{}
			t.Status = "open"
			if step.Valid {
				t.setAttempt(&attempt, step.Int64, started.Int64, finished, version)
				t.Testing.Attempt = &attempt
				if attempt.Outcome == "succeeded" {
					t.Status = "closed"
				}
			}
			tasks = append(tasks, t)
			continue
		}
		// A round is keyed by its target (zero for a final review).
		// A fix is keyed by a decision and a positive finding number.
		key := [2]int64{t.ReviewID, t.Finding}
		if kind == "task-review" || kind == "task-reopened" {
			key[0] = t.TaskID
		} else if t.Finding == 0 {
			key[0] = t.ReviewTarget
		}
		if kind != "review-task-added" {
			if i, ok := pending[key]; ok {
				task := &tasks[i]
				task.version = max(task.version, t.version)
				if kind == "task-reopened" {
					task.ReviewSuperseded = true
				} else if kind != "correction-check" {
					task.ReviewID = t.version
				}
				if kind != "correction-check" || outcome == "passed" {
					task.Status = "closed"
					delete(pending, key)
				}
			}
			continue
		}
		var entry reviewEntry
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		t.ReviewTask = true
		t.Summary = entry.Summary
		t.reviewDetails = entry.Details
		t.unmet = []int64{}
		t.Status = "open"
		if step.Valid {
			t.setAttempt(&attempt, step.Int64, started.Int64, finished, version)
			t.ReviewAttempt = &attempt
		}
		pending[key] = len(tasks)
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (t *taskState) setAttempt(attempt *rpc.ReviewAttempt, step, started int64, finished sql.NullInt64, version int64) {
	attempt.StepID = step
	attempt.StartedAt = time.UnixMicro(started).UTC().Format(time.RFC3339Nano)
	t.version = max(t.version, version)
	if finished.Valid {
		attempt.FinishedAt = time.UnixMicro(finished.Int64).UTC().Format(time.RFC3339Nano)
	} else {
		t.Status = "active"
	}
}

func (t *taskState) loadFinding(ctx context.Context, tx *sql.Tx, view planView) error {
	var raw []byte
	state := findingState{reviewID: t.ReviewID}
	if t.ReviewTarget != 0 {
		if err := tx.QueryRowContext(ctx, "SELECT report FROM review_activity WHERE session_id=? AND event_id=?", view.SessionID, t.ReviewID).Scan(&raw); err != nil {
			return err
		}
		review, err := rpc.ParseTaskReview(raw)
		if err != nil {
			return err
		}
		state.taskID = &t.ReviewTarget
		state.findings = *review.Findings
	} else {
		if err := tx.QueryRowContext(ctx, "SELECT report FROM session_reviews WHERE session_id=? AND event_id=?", view.SessionID, t.ReviewID).Scan(&raw); err != nil {
			return err
		}
		review, err := rpc.ParseReview(raw)
		if err != nil {
			return err
		}
		state.findings = review.Findings
	}
	if err := state.load(ctx, tx, view); err != nil {
		return err
	}
	for _, item := range state.items {
		if item.Finding == t.Finding {
			t.corrections.items = []rpc.CorrectionState{item}
			return nil
		}
	}
	return rpc.ErrInvalidCorrection
}

// Overlay review progress only after the normal workflow decides what can
// run. In particular, an open round must allow the decision that closes it.
func (w *workflow) present(ctx context.Context, tx *sql.Tx) (rpc.SessionNext, error) {
	next, err := w.recommend(ctx, tx)
	if err != nil || w.identity.Revision == nil {
		return next, err
	}
	tasks := w.markers
	if len(tasks) == 0 && len(w.delivery) == 0 {
		return next, err
	}
	byTarget := map[int64][]taskState{}
	for _, t := range tasks {
		if t.Testing != nil && t.Status != "closed" {
			if w.clocks == nil {
				w.clocks, err = readTaskClocks(ctx, tx, w.view.SessionID)
				if err != nil {
					return next, err
				}
			}
			t.Work = w.clocks.clock(t.TaskID).work(t.Status, w.clocks.global)
			// A hold suspends the recommendation while retaining the same attempt.
			// Review and correction actions retain their own selection.
			switch next.Action {
			case "session-resume", "blocked", "answer", "revise":
				next.TestingTask = &t.TaskSummary
			}
			if next.TestingTask != nil && next.TestingTask.TaskID == t.TaskID {
				next.TestingTask.Work = t.Work
			}
		}
		byTarget[t.ReviewTarget] = append(byTarget[t.ReviewTarget], t)
		next.Total++
		if t.Status == "closed" {
			next.Completed++
		} else if t.ReviewTask && next.TestingTask == nil && t.isNext(next) {
			next.ReviewTaskID = t.TaskID
			if t.Status == "active" && reviewReady(next, t.TaskID) {
				next.ReviewAttempt = t.ReviewAttempt
			}
		}
	}
	ordered := make([]taskState, 0, next.Total)
	for _, t := range w.tasks {
		ordered = append(ordered, t)
		ordered = append(ordered, byTarget[t.TaskID]...)
	}
	w.tasks = append(ordered, byTarget[0]...)
	for _, task := range w.delivery {
		w.tasks = append(w.tasks, task)
		next.Total++
		if task.Status == "closed" {
			next.Completed++
		} else if task.Status == "blocked" {
			w.blocked++
		} else if next.DeliveryTask == nil {
			// A pause, draft, blocker or invalidated check can suspend delivery.
			next.DeliveryTask = &task.TaskSummary
		}
	}
	return next, nil
}

func (t taskState) isNext(next rpc.SessionNext) bool {
	switch next.Action {
	case "review", "verify":
		return t.ReviewTarget == 0 && t.Finding == 0
	case "task-review":
		return next.Actor == "reviewer" && t.ReviewTarget == *next.TaskID && t.Finding == 0
	case "correct":
		for _, correction := range next.Corrections {
			if correction.Latest == nil || correction.Latest.Outcome != "passed" {
				return correction.ReviewID == t.ReviewID && correction.Finding == t.Finding
			}
		}
	}
	return false
}
