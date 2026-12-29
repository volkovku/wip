package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func RecordReview(db *sql.DB, now func() time.Time) rpc.ReviewWriter {
	return func(ctx context.Context, params rpc.ReviewParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "session-review", "session-review", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			w, err := readWorkflow(ctx, tx, params.SessionID, 0)
			view := w.view
			if err != nil {
				return nil, err
			}
			if w.identity.Revision == nil {
				return nil, rpc.ErrPlanNotFound
			}
			if view.Revision != params.Report.Revision {
				return nil, rpc.ErrStaleRevision
			}
			if w.source == nil && params.Report.SourceRevision != nil {
				// A review can introduce the first source only when no required checks
				// depend on earlier, unbound passes.
				w.applicable = nil
			}
			if err := w.requireReady(ctx, tx, true); err != nil {
				return nil, err
			}
			if err := w.checkDeliveryReview(ctx, tx, params.Report); err != nil {
				return nil, err
			}
			if err := requireBase(ctx, tx, params.SessionID, params.Report.SourceRevision); err != nil {
				return nil, err
			}
			if w.source != nil && !matchesSource(params.Report, w.source) {
				return nil, rpc.ErrStaleSource
			}
			if err := validateReviewDecision(ctx, tx, view, params.Report.Decision, params.Report.Findings, params.Report.SourceRevision != nil); err != nil {
				return nil, err
			}
			scope.invocation = params.InvocationID
			scope.actor = &params.Report.Reporter
			scope.revision = &view.Revision
			scope.review = params.Report
			if err := finishReviewStep(ctx, tx, scope, at, 0, 0, 0, "succeeded"); err != nil {
				return nil, err
			}
			return &rpc.ReviewResult{StartResult: view.StartResult, Revision: view.Revision, Decision: params.Report.Decision, Reporter: params.Report.Reporter}, nil
		})
	}
}

func saveReview(ctx context.Context, tx *sql.Tx, result *rpc.ReviewResult, report *rpc.ReviewReport, event int64) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	result.EventID = event
	_, err = tx.ExecContext(ctx, "INSERT INTO session_reviews(event_id,session_id,revision,report) VALUES(?,?,?,?)", event, result.SessionID, result.Revision, string(data))
	if err != nil || report.Delivery == "" {
		return err
	}
	return addDelivery(ctx, tx, result)
}

func matchesSource(report *rpc.ReviewReport, source *rpc.Source) bool {
	if source == nil {
		return report.SourceRevision == nil
	}
	return report.SourceRevision != nil && report.SourceDigest != nil && *report.SourceRevision == source.Revision && *report.SourceDigest == source.Digest
}

func latestReview(ctx context.Context, tx *sql.Tx, id string, revision int64) (*rpc.ReviewReport, int64, error) {
	var event int64
	var raw []byte
	after, err := latestReopen(ctx, tx, id, nil)
	if err != nil {
		return nil, 0, err
	}
	err = tx.QueryRowContext(ctx, "SELECT event_id, report FROM session_reviews WHERE session_id=? AND revision=? AND event_id>? ORDER BY event_id DESC LIMIT 1", id, revision, after).Scan(&event, &raw)
	if err == sql.ErrNoRows {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	report, err := rpc.ParseReview(raw)
	return report, event, err
}
