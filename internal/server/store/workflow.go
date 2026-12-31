package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

type taskState struct {
	reviewDetails string
	review        *rpc.TaskReviewState
	corrections   findingState
	rpc.TaskSummary
	version     int64
	holder      string
	handoff     bool
	stepID      sql.NullInt64
	blockReason *string
	unmet       []int64
}

// Both claiming and completion require an open task without outstanding blocks.
func (task taskState) eligible() bool {
	return task.Status != "closed" && task.blockReason == nil && len(task.unmet) == 0
}

type workflow struct {
	markers           []taskState
	testing           *taskState
	clocks            *taskClocks
	delivery          []taskState
	draft             *rpc.PlanDraft
	source            *rpc.Source
	sourceBoundary    int64
	checkpointBase    string
	checkpointBlocker string
	reviewCurrent     bool
	applicable        []rpc.CheckSummary
	applicableEvents  []int64
	reviewEvent       int64
	finalFindings     findingState
	review            *rpc.ReviewReport
	reports           []rpc.CheckSummary
	view              planView
	identity          rpc.QueryIdentity
	tasks             []taskState
	earlierReview     *taskState
	completed         int
	blocked           int
}

func readWorkflow(ctx context.Context, tx *sql.Tx, id string, selected int64) (workflow, error) {
	view, draft, err := loadWorkflowPlan(ctx, tx, id)
	return readWorkflowView(ctx, tx, id, selected, view, draft, err)
}

func readWorkflowView(ctx context.Context, tx *sql.Tx, id string, selected int64, view planView, draft *rpc.PlanDraft, err error) (workflow, error) {
	w := workflow{draft: draft, view: view, identity: rpc.QueryIdentity{StartResult: view.StartResult}}
	if err == rpc.ErrPlanNotFound {
		return w, nil
	}
	if err != nil {
		return w, err
	}
	w.identity.Revision = &view.Revision
	w.identity.Approval = &view.Approval
	err = tx.QueryRowContext(ctx, `SELECT coalesce((SELECT json_extract(report,'$.blocker') FROM checkpoints
WHERE session_id=? AND revision=? ORDER BY event_id DESC LIMIT 1),'')`, id, view.Revision).Scan(&w.checkpointBlocker)
	if err != nil {
		return w, err
	}
	reviews, err := view.taskReviews(ctx, tx)
	if err != nil {
		return w, err
	}
	// The current definition supplies membership and order. The step paired with
	// a task-started event identifies the claim across revisions.
	rows, err := tx.QueryContext(ctx, `WITH claims AS (
 SELECT e.task_id,e.actor_id,e.step_id FROM events e JOIN steps s USING(session_id,step_id)
 WHERE e.session_id=? AND e.kind='step-started' AND s.finished_at IS NULL
 AND EXISTS(SELECT 1 FROM events WHERE session_id=e.session_id AND invocation_id=e.invocation_id AND kind='task-started')
)
SELECT json_extract(item.value,'$.ID'),json_extract(item.value,'$.Summary'),coalesce(t.state,'open'),coalesce(c.actor_id,''),c.step_id,EXISTS(SELECT 1 FROM task_handoffs WHERE session_id=t.session_id AND task_id=t.task_id),b.reason,
(SELECT json_group_array(d.prerequisite_id ORDER BY d.prerequisite_id) FROM task_dependencies d JOIN tasks p ON p.session_id=d.session_id AND p.task_id=d.prerequisite_id
WHERE d.session_id=t.session_id AND d.revision=? AND d.task_id=t.task_id AND p.state<>'closed')
FROM json_each(?,'$.Tasks') item
LEFT JOIN tasks t ON t.session_id=? AND t.task_id=json_extract(item.value,'$.ID')
LEFT JOIN claims c ON c.task_id=t.task_id
LEFT JOIN task_blocks b ON b.session_id=t.session_id AND b.task_id=t.task_id
WHERE item.type='object' AND (?=0 OR json_extract(item.value,'$.ID')=? OR ?) ORDER BY item.key`, id, view.Revision, view.definition, id, selected, selected, len(reviews) > 0)
	if err != nil {
		return w, err
	}
	defer rows.Close()
	for rows.Next() {
		var task taskState
		var unmet string
		if err := rows.Scan(&task.TaskID, &task.Summary, &task.Status, &task.holder, &task.stepID, &task.handoff, &task.blockReason, &unmet); err != nil {
			return w, err
		}
		task.review = reviews[task.TaskID]
		if selected != 0 && task.TaskID != selected {
			// Only reviews before the selected task can block its progress.
			if w.earlierReview == nil && task.pendingReview() {
				w.earlierReview = &task
			}
			continue
		}
		if err := json.Unmarshal([]byte(unmet), &task.unmet); err != nil {
			return w, err
		}
		if task.Status == "closed" {
			w.completed++
		} else if !task.eligible() {
			task.Status = "blocked"
			w.blocked++
		} else if task.stepID.Valid {
			task.Status = "active"
		}
		w.tasks = append(w.tasks, task)
		if selected != 0 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return w, err
	}
	if err := w.readTaskCorrections(ctx, tx); err != nil {
		return w, err
	}
	if err := w.readFinalCorrections(ctx, tx); err != nil {
		return w, err
	}
	if selected == 0 {
		var event int64
		excluded := map[int64]bool{}
		w.source, w.sourceBoundary, err = sourceRun(ctx, tx, id, view.Revision, excluded)
		if err != nil {
			return w, err
		}
		w.checkpointBase, err = checkpointBase(ctx, tx, id)
		if err != nil {
			return w, err
		}
		w.markers, err = reviewTasks(ctx, tx, view)
		if err != nil {
			return w, err
		}
		marked := len(w.markers) > 0
		if !marked {
			marked, err = view.hasReviewTasks(ctx, tx)
			if err != nil {
				return w, err
			}
		}
		// Marked rounds require fresh final evidence after early fixes too,
		// even when the reported source stays the same.
		var lastCorrection int64
		err = tx.QueryRowContext(ctx, `SELECT coalesce(max(event_id),0) FROM events
 WHERE session_id=? AND revision=? AND kind='correction-check' AND (task_id IS NULL OR ?)`, id, view.Revision, marked).Scan(&lastCorrection)
		if err != nil {
			return w, err
		}
		var testingTask int64
		for i := range w.markers {
			marker := &w.markers[i]
			if marker.Testing != nil && !marker.Testing.Superseded && marker.Testing.ReviewID == w.finalFindings.reviewID && w.source != nil && marker.Testing.Source == *w.source {
				w.testing = marker
				testingTask = marker.TaskID
			}
		}
		// Choose the latest report per name only after discarding late events.
		seen := map[string]bool{}
		err = readChecks(ctx, tx, id, view.Revision, nil, false, w.sourceBoundary, testingTask, func(eventID, _ int64, summary rpc.CheckSummary, source rpc.Source) {
			name := plan.CheckName(summary.Name)
			if eventID <= lastCorrection || excluded[eventID] || seen[name] {
				return
			}
			seen[name] = true
			w.reports = append(w.reports, summary)
			if marked && w.source == nil {
				return
			}
			// A current invalidation may omit the base or both identifiers.
			// Keep passes bound to the exact pair and respect the run boundary.
			invalidates := summary.Outcome == "invalidated" && w.source != nil &&
				(strings.Trim(source.Digest, " ") == "" || source.Digest == w.source.Digest)
			if w.source == nil || eventID > w.sourceBoundary && (source == *w.source || invalidates) {
				w.applicable = append(w.applicable, summary)
				w.applicableEvents = append(w.applicableEvents, eventID)
			}
		})
		if err != nil {
			return w, err
		}
		w.review, event, err = latestReview(ctx, tx, id, view.Revision)
		if err != nil {
			return w, err
		}
		w.reviewEvent = event
		if w.testing != nil {
			if w.reviewEvent != w.testing.Testing.ReviewID {
				w.testing = nil
			} else if w.testing.Status == "closed" {
				checks, err := w.sessionChecks(ctx, tx)
				if err != nil {
					return w, err
				}
				if checks.Pending > 0 {
					w.testing.Status = "open"
				}
			}
		}
		w.reviewCurrent = w.review != nil && !excluded[event] && event > w.sourceBoundary && matchesSource(w.review, w.source)
		// The first marked round can follow a legacy approval. Keep the report
		// in history but apply the same completion rules as for new decisions.
		if marked && w.reviewCurrent && w.review.Decision == "approved" {
			w.reviewCurrent = event > lastCorrection && w.review.SourceRevision != nil && len(w.review.Findings) == 0
		}
		if w.reviewCurrent && w.review.Delivery != "" {
			w.clocks, err = readTaskClocks(ctx, tx, id)
			if err != nil {
				return w, err
			}
			w.delivery, err = deliveryTasks(ctx, tx, w.view, w.reviewEvent, w.review.Delivery, w.clocks)
			if err != nil {
				return w, err
			}
		}
	}
	if selected != 0 && len(w.tasks) > 0 {
		err = view.readTaskVersion(ctx, tx, &w.tasks[0])
	}
	return w, err
}

func (w workflow) recommend(ctx context.Context, tx *sql.Tx) (rpc.SessionNext, error) {
	result := rpc.SessionNext{Draft: w.draft, QueryIdentity: w.identity, Actor: "agent", Completed: w.completed, Total: len(w.tasks)}
	if w.identity.Revision == nil {
		var issue string
		if err := tx.QueryRowContext(ctx, "SELECT issue_value FROM sessions WHERE session_id=?", w.view.SessionID).Scan(&issue); err != nil {
			return result, err
		}
		result.Goal = rpc.Goal(issue)
	} else if err := tx.QueryRowContext(ctx, "SELECT json_extract(?,'$.Goal')", w.view.definition).Scan(&result.Goal); err != nil {
		return result, err
	}
	decision := planAction(w.view)
	if decision.Action == "continue" && w.draft != nil && w.draft.QuestionState != "" {
		decision.Action = w.draft.QuestionState
		decision.Revision = w.draft.Revision
	}
	result.Action = decision.Action
	switch decision.Action {
	case "finished":
		result.Reason = "Session finished"
	case "session-resume":
		result.Reason = "Run session-resume"
		if decision.Reason != "" {
			result.Reason += ". " + shortText(decision.Reason)
		}
	case "import":
		result.Reason = "Import a plan"
	case "revise":
		result.Reason = fmt.Sprintf("Read the answers for revision %d and prepare a new revision", decision.Revision)
	case "answer":
		result.Actor = "owner"
		result.Reason = fmt.Sprintf("Answer the questions on Full plan for revision %d", decision.Revision)
	case "approve":
		result.Actor = "owner"
		result.Reason = fmt.Sprintf("Approve revision %d", w.view.Revision)
	case "correct":
		result.Reason = fmt.Sprintf("Correct revision %d. %s", w.view.Revision, shortText(decision.Reason))
	default:
		if w.checkpointBlocker != "" {
			result.Action = "blocked"
			result.Reason = w.blockerReason()
			return result, nil
		}
		if w.recommendTaskReview(&result) {
			return result, nil
		}
		if w.completed == len(w.tasks) {
			if w.finalFindings.recommend(&result) {
				return result, nil
			}
			checks, err := w.sessionChecks(ctx, tx)
			if err != nil {
				return result, err
			}
			if w.recommendTesting(&result, checks) {
				return result, nil
			}
			result.Action = "review"
			result.Reason = "Review the completed work"
			if first := checks.First; first != nil {
				result.Action = "verify"
				result.Reason = fmt.Sprintf("Run the final session checks. Check #%d %q (%s).", first.Position, excerpt(first.Name, 256), first.Outcome)
				if w.testing == nil && w.draft == nil && w.source != nil && w.reviewEvent != 0 && w.reviewEvent == w.finalFindings.reviewID {
					result.Reason += fmt.Sprintf(" Register repeat testing with task-add --testing-task --review-id %d.", w.reviewEvent)
				}
			} else if w.reviewCurrent && w.review.Decision == "approved" {
				if w.draft != nil {
					result.Action = "draft-decision"
					result.Actor = "owner"
					result.Reason = fmt.Sprintf("Resolve draft revision %d before closing the session", w.draft.Revision)
					return result, nil
				}
				if w.recommendDelivery(&result) {
					return result, nil
				}
				result.Action = "session-finish"
				result.Reason = "Run session-finish"
				var open sql.NullInt64
				if err := tx.QueryRowContext(ctx, "SELECT min(step_id) FROM steps WHERE session_id=? AND finished_at IS NULL", w.view.SessionID).Scan(&open); err != nil {
					return result, err
				}
				if open.Valid {
					result.Action = "step-finish"
					result.Reason = fmt.Sprintf("Run step-finish %d before closing the session", open.Int64)
				}
			}
		} else if w.completed+w.blocked == len(w.tasks) {
			result.Action = "blocked"
			result.Reason = w.blockedReason()
		} else {
			w.selectTask(&result)
		}
	}
	return result, nil
}

func (w workflow) selectTask(next *rpc.SessionNext) {
	for _, status := range []string{"active", "resume", "open"} {
		for _, task := range w.tasks {
			if status == "resume" {
				if task.Status != "open" || !task.handoff {
					continue
				}
			} else if task.Status != status {
				continue
			}
			next.TaskID = &task.TaskID
			next.Summary = &task.Summary
			verb := "Start"
			next.Action = "start"
			switch status {
			case "resume":
				verb = "Resume"
				next.Action = "resume"
			case "active":
				verb = "Continue"
				next.Actor = task.holder
				next.Action = "continue"
			}
			next.Reason = fmt.Sprintf("%s #%d %s", verb, task.TaskID, shortText(task.Summary))
			return
		}
	}
}

func shortText(value string) string {
	return excerpt(value, 1024)
}

func (w workflow) blockerReason() string {
	hint := "Session blocked. Update the checkpoint with wip checkpoint-set --session-id " + w.view.SessionID + " <report> using next_action and the latest if_event_id. "
	return hint + excerpt(w.checkpointBlocker, 1024-len(hint))
}
func excerpt(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit] + "…"
}

func (w workflow) blockedReason() string {
	var parts []string
	for _, task := range w.tasks {
		if task.Status != "blocked" {
			continue
		}
		if len(parts) == 3 {
			parts = append(parts, fmt.Sprintf("%d more", w.blocked-3))
			break
		}
		part := fmt.Sprintf("#%d", task.TaskID)
		if task.blockReason != nil {
			part += " " + excerpt(*task.blockReason, 160)
		}
		if len(task.unmet) > 0 {
			part += " requires"
			for i, id := range task.unmet {
				if i == 4 {
					part += fmt.Sprintf(" and %d more", len(task.unmet)-4)
					break
				}
				part += fmt.Sprintf(" #%d", id)
			}
		}
		parts = append(parts, part)
	}
	return "Blocked. " + strings.Join(parts, ", ") + ". See task-show for details"
}

func (w workflow) sessionChecks(ctx context.Context, tx *sql.Tx) (rpc.ContextChecks, error) {
	var body string
	err := tx.QueryRowContext(ctx, `SELECT json_extract(value,'$.Body') FROM json_each(?,'$.Shared') WHERE json_extract(value,'$.Title')='Checks'`, w.view.definition).Scan(&body)
	if err == sql.ErrNoRows {
		return rpc.ContextChecks{}, nil
	}
	if err != nil {
		return rpc.ContextChecks{}, err
	}
	return plan.PendingChecks(body, w.applicable), nil
}

func (view planView) readTaskVersion(ctx context.Context, tx *sql.Tx, task *taskState) error {
	err := tx.QueryRowContext(ctx, `SELECT max(event_id) FROM events WHERE session_id=? AND (task_id=? AND (revision IS NULL OR revision<=?) OR revision=? AND kind IN ('plan-imported','plan-edited','plan-approved','plan-rejected','task-added','task-edited','task-moved','task-deleted','dependency-added','dependency-removed','check-added','check-edited','check-deleted','requirement-added','requirement-edited','requirement-deleted','example-added','example-edited','example-deleted','criterion-added','criterion-mapped','criterion-edited','criterion-deleted'))`, view.SessionID, task.TaskID, view.Revision, view.Revision).Scan(&task.version)
	return err
}
