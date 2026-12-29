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
			if report.Decision != "" {
				if err := finishReviewStep(ctx, tx, scope, at, 0, 0, *params.TaskID, "succeeded"); err != nil {
					return nil, err
				}
			}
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
	if err := requireBase(ctx, tx, w.view.SessionID, &report.SourceRevision); err != nil {
		return err
	}
	source, boundary, err := sourceRun(ctx, tx, w.view.SessionID, w.view.Revision, nil)
	if err != nil {
		return err
	}
	if source != nil && (source.Revision != report.SourceRevision || source.Digest != report.SourceDigest) {
		return rpc.ErrStaleReview
	}
	// After A → B → A a worker can request a new review, but cannot reply
	// to a request from the earlier A.
	sameSource := current != nil && matchesRequest(current, &rpc.Source{Revision: report.SourceRevision, Digest: report.SourceDigest}, boundary)
	if report.RequestID != 0 {
		if !sameSource || current.EventID != report.RequestID || current.Report.Risk == "" {
			return rpc.ErrStaleReview
		}
		return validateReviewDecision(ctx, tx, w.view, report.Decision, *report.Findings, true)
	}
	if sameSource && current.Report.Risk == report.Risk {
		return fmt.Errorf("%w. Review already requested", rpc.ErrSessionPending)
	}
	return nil
}

func matchesRequest(request *rpc.TaskReviewState, source *rpc.Source, boundary int64) bool {
	return request.EventID > boundary && (source == nil || request.Report.SourceRevision == source.Revision && request.Report.SourceDigest == source.Digest)
}

func (task taskState) pendingReview() bool {
	return task.review != nil && task.review.Report.Decision != "approved"
}

func (w workflow) recommendTaskReview(next *rpc.SessionNext) bool {
	for _, task := range w.tasks {
		if !task.pendingReview() {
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
		wrongBase := w.checkpointBase != "" && task.review.Report.SourceRevision != w.checkpointBase
		if task.review.Report.Decision == "changes_requested" || wrongBase || !matchesRequest(task.review, w.source, w.sourceBoundary) {
			next.Actor = "agent"
			next.Reason = fmt.Sprintf("Create a fresh task-review request for task #%d · %s", task.TaskID, excerpt(risk, 512))
		} else {
			next.Reason = fmt.Sprintf("Request #%d · review task #%d · %s", task.review.EventID, task.TaskID, excerpt(risk, 512))
		}
		return true
	}
	return false
}
