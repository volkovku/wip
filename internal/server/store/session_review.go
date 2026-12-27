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
			if err := w.requireReady(ctx, tx, true); err != nil {
				return nil, err
			}
			scope.invocation = params.InvocationID
			scope.actor = &params.Report.Reporter
			scope.revision = &view.Revision
			scope.review = params.Report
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
	return err
}

func latestReview(ctx context.Context, tx *sql.Tx, id string, revision int64) (*rpc.ReviewReport, error) {
	var raw []byte
	after, err := latestReopen(ctx, tx, id, nil)
	if err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, "SELECT report FROM session_reviews WHERE session_id=? AND revision=? AND event_id>? ORDER BY event_id DESC LIMIT 1", id, revision, after).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rpc.ParseReview(raw)
}
