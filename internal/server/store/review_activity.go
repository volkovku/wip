package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
)

func saveActivity(ctx context.Context, tx *sql.Tx, result *rpc.ReviewActivityResult, report json.RawMessage, event int64) error {
	result.EventID = event
	_, err := tx.ExecContext(ctx, "INSERT INTO review_activity(event_id,session_id,revision,task_id,report) VALUES (?,?,?,?,?)", event, result.SessionID, result.Revision, result.TaskID, string(report))
	return err
}

func (view planView) taskReviews(ctx context.Context, tx *sql.Tx) (map[int64]*rpc.TaskReviewState, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.task_id,a.event_id,a.report FROM review_activity a
JOIN events e USING(event_id)
WHERE a.session_id=? AND a.revision=? AND e.kind='task-review'
AND a.event_id=(SELECT max(b.event_id) FROM review_activity b JOIN events t USING(event_id)
WHERE b.session_id=a.session_id AND b.revision=a.revision AND b.task_id=a.task_id AND t.kind='task-review')
AND a.event_id>(SELECT coalesce(max(event_id),0) FROM events WHERE session_id=a.session_id AND task_id=a.task_id AND kind IN ('task-completed','task-reopened'))`, view.SessionID, view.Revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reviews := map[int64]*rpc.TaskReviewState{}
	for rows.Next() {
		var taskID int64
		var raw []byte
		state := &rpc.TaskReviewState{}
		if err := rows.Scan(&taskID, &state.EventID, &raw); err != nil {
			return nil, err
		}
		state.Report, err = rpc.ParseTaskReview(raw)
		if err != nil {
			return nil, err
		}
		reviews[taskID] = state
	}
	return reviews, rows.Err()
}

func (w *workflow) readTaskCorrections(ctx context.Context, tx *sql.Tx) error {
	for i := range w.tasks {
		task := &w.tasks[i]
		if task.review != nil && task.review.Report.Decision == "changes_requested" {
			state := findingState{reviewID: task.review.EventID, taskID: &task.TaskID, findings: *task.review.Report.Findings}
			if err := state.load(ctx, tx, w.view); err != nil {
				return err
			}
			var raw []byte
			if err := tx.QueryRowContext(ctx, "SELECT report FROM review_activity WHERE session_id=? AND event_id=?", w.view.SessionID, task.review.Report.RequestID).Scan(&raw); err != nil {
				return err
			}
			request, err := rpc.ParseTaskReview(raw)
			if err != nil {
				return err
			}
			state.risk = request.Risk
			task.corrections = state
		}
	}
	return nil
}

type findingState struct {
	finalReport *rpc.ReviewReport
	reviewID    int64
	taskID      *int64
	findings    []string
	risk        string
	items       []rpc.CorrectionState
	events      map[int64]int64
	view        planView
}

func (state *findingState) load(ctx context.Context, tx *sql.Tx, view planView) error {
	state.view = view
	state.events = map[int64]int64{}
	rows, err := tx.QueryContext(ctx, `SELECT e.kind,a.report,a.event_id FROM review_activity a JOIN events e USING(event_id)
 WHERE a.session_id=? AND a.revision=? AND a.task_id IS ? AND a.event_id>? AND json_extract(a.report,'$.review_id')=? ORDER BY a.event_id`, view.SessionID, view.Revision, state.taskID, state.reviewID, state.reviewID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var raw []byte
		var eventID int64
		if err := rows.Scan(&kind, &raw, &eventID); err != nil {
			return err
		}
		switch kind {
		case "correction-add":
			batch, err := rpc.ParseCorrectionBatch(raw)
			if err != nil {
				return err
			}
			for _, item := range batch.Corrections {
				state.items = append(state.items, rpc.CorrectionState{ReviewID: state.reviewID, Correction: item, Text: state.findings[item.Finding-1]})
			}
		case "correction-check":
			report, err := rpc.ParseCorrectionCheck(raw)
			if err != nil {
				return err
			}
			for i, item := range state.items {
				if item.Finding == report.Finding {
					state.items[i].Latest = &report.CheckReport
					state.events[item.Finding] = eventID
					break
				}
			}
		}
	}
	return rows.Err()
}

func (w *workflow) readFinalCorrections(ctx context.Context, tx *sql.Tx) error {
	var raw []byte
	var review int64
	err := tx.QueryRowContext(ctx, "SELECT event_id, report FROM session_reviews WHERE session_id=? AND revision=? ORDER BY event_id DESC LIMIT 1", w.view.SessionID, w.view.Revision).Scan(&review, &raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	report, err := rpc.ParseReview(raw)
	if err != nil {
		return err
	}
	if report.Decision == "changes_requested" {
		w.finalFindings = findingState{reviewID: review, findings: report.Findings, finalReport: report}
		return w.finalFindings.load(ctx, tx, w.view)
	}
	return nil
}

func currentFindings(ctx context.Context, tx *sql.Tx, id string, revision, review int64) (findingState, error) {
	w, err := readWorkflow(ctx, tx, id, 0)
	if err != nil {
		return findingState{}, err
	}
	if w.identity.Revision == nil {
		return findingState{}, rpc.ErrPlanNotFound
	}
	if w.view.Revision != revision {
		return findingState{}, rpc.ErrStaleRevision
	}
	if w.view.Approval != "approved" {
		return findingState{}, rpc.ErrApprovalRequired
	}
	if w.view.paused {
		return findingState{}, rpc.ErrSessionPaused
	}
	if w.finalFindings.reviewID == review {
		return w.finalFindings, nil
	}
	for _, task := range w.tasks {
		if task.corrections.reviewID == review {
			return task.corrections, nil
		}
	}
	return findingState{}, rpc.ErrInvalidCorrection
}

func (state findingState) record(scope *transitionScope, params rpc.ReviewActivityParams, actor string) *rpc.ReviewActivityResult {
	scope.actor = &actor
	scope.TaskID = state.taskID
	scope.revision = &state.view.Revision
	scope.invocation = params.InvocationID
	scope.activity = params.Report
	return &rpc.ReviewActivityResult{StartResult: state.view.StartResult, Revision: state.view.Revision, TaskID: state.taskID}
}

func (state findingState) pending() *rpc.CorrectionState {
	if len(state.findings) == 0 {
		return nil
	}
	if len(state.items) == 0 {
		return &rpc.CorrectionState{ReviewID: state.reviewID, Text: state.findings[0]}
	}
	for i, item := range state.items {
		if item.Latest == nil || item.Latest.Outcome != "passed" {
			return &state.items[i]
		}
	}
	return nil
}

func (state findingState) recommend(next *rpc.SessionNext) bool {
	pending := state.pending()
	if pending == nil {
		return false
	}
	next.Action = "correct"
	next.Corrections = state.items
	next.Reason = fmt.Sprintf("Correct review #%d. %s", state.reviewID, excerpt(pending.Text, 512))
	if pending.Finding != 0 {
		next.Reason = fmt.Sprintf("Correct review #%d finding #%d. %s", state.reviewID, pending.Finding, excerpt(pending.Location, 512))
	}
	return true
}
