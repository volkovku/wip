package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func RecordTaskReview(db *sql.DB, now func() time.Time) rpc.ReviewActivityWriter {
	return func(ctx context.Context, params rpc.ReviewActivityParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "task-review", "task-review", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			report, err := rpc.ParseTaskReview(params.Report)
			if err != nil {
				return nil, err
			}
			w, err := readWorkflow(ctx, tx, params.SessionID, *params.TaskID)
			if err != nil {
				return nil, err
			}
			if w.identity.Revision == nil {
				return nil, rpc.ErrPlanNotFound
			}
			if report.Revision != w.view.Revision {
				return nil, rpc.ErrStaleRevision
			}
			if w.view.Approval != "approved" {
				return nil, rpc.ErrApprovalRequired
			}
			if w.view.paused {
				return nil, rpc.ErrSessionPaused
			}
			if len(w.tasks) == 0 {
				return nil, rpc.ErrTaskNotFound
			}
			task := w.tasks[0]
			if task.Status != "closed" {
				return nil, fmt.Errorf("%w. Task must be closed before review", rpc.ErrSessionPending)
			}
			if err := validateTaskReview(ctx, tx, w, task, report); err != nil {
				return nil, err
			}
			scope.actor = &report.Reporter
			scope.revision = &report.Revision
			scope.TaskID = params.TaskID
			scope.invocation = params.InvocationID
			scope.activity = params.Report
			return &rpc.ReviewActivityResult{StartResult: w.view.StartResult, TaskID: params.TaskID, Revision: report.Revision}, nil
		})
	}
}

func validateTaskReview(ctx context.Context, tx *sql.Tx, w workflow, task taskState, report rpc.TaskReview) error {
	current := task.review
	if task.corrections.pending() != nil {
		return rpc.ErrInvalidCorrection
	}
	if task.corrections.risk != "" && report.Risk != task.corrections.risk {
		return rpc.ErrStaleReview
	}
	if report.RequestID != 0 {
		if current == nil || current.EventID != report.RequestID || current.Report.Risk == "" || current.Report.SourceRevision != report.SourceRevision || current.Report.SourceDigest != report.SourceDigest {
			return rpc.ErrStaleReview
		}
	}
	if report.RequestID != 0 || task.corrections.risk != "" {
		source, err := reviewSource(ctx, tx, w.view.SessionID, w.view.Revision)
		if err != nil {
			return err
		}
		if source != nil && (source.Revision != report.SourceRevision || source.Digest != report.SourceDigest) {
			return rpc.ErrStaleReview
		}
	}
	if current != nil && current.Report.Risk == report.Risk && current.Report.SourceRevision == report.SourceRevision && current.Report.SourceDigest == report.SourceDigest {
		return fmt.Errorf("%w. Review already requested", rpc.ErrSessionPending)
	}
	return nil
}

type reviewSourcePair struct{ Revision, Digest string }

// The integrated source reader also includes checkpoint and final review reports.
func reviewSource(ctx context.Context, tx *sql.Tx, id string, revision int64) (*reviewSourcePair, error) {
	var source reviewSourcePair
	err := tx.QueryRowContext(ctx, `SELECT json_extract(report,'$.source_revision'),json_extract(report,'$.source_digest')
 FROM (
 SELECT event_id,report FROM check_reports WHERE session_id=?1 AND revision=?2 AND task_id IS NULL
 UNION ALL
 SELECT a.event_id,a.report FROM review_activity a JOIN events e USING(event_id) WHERE a.session_id=?1 AND a.revision=?2 AND e.kind='correction-check'
 ) WHERE json_extract(report,'$.source_digest') IS NOT NULL AND json_extract(report,'$.source_revision') IS NOT NULL ORDER BY event_id DESC LIMIT 1`, id, revision).Scan(&source.Revision, &source.Digest)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &source, err
}

func (w workflow) recommendTaskReview(next *rpc.SessionNext) bool {
	for _, task := range w.tasks {
		if task.review == nil || task.review.Report.Decision == "approved" {
			continue
		}
		if task.corrections.recommend(next) {
			return true
		}
		next.TaskID = &task.TaskID
		next.Summary = &task.Summary
		next.Actor = "reviewer"
		next.Action = "task-review"
		risk := task.review.Report.Risk
		if task.corrections.risk != "" {
			risk = task.corrections.risk
		}
		next.Reason = fmt.Sprintf("Request #%d · review task #%d · %s", task.review.EventID, task.TaskID, excerpt(risk, 512))
		return true
	}
	return false
}
