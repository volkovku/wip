package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func CheckCorrection(db *sql.DB, now func() time.Time) rpc.ReviewActivityWriter {
	return func(ctx context.Context, params rpc.ReviewActivityParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "correction-check", "correction-check", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			report, err := rpc.ParseCorrectionCheck(params.Report)
			if err != nil {
				return nil, err
			}
			state, err := currentFindings(ctx, tx, params.SessionID, report.Revision, report.ReviewID)
			if err != nil {
				return nil, err
			}
			if err := requireBase(ctx, tx, params.SessionID, report.SourceRevision); err != nil {
				return nil, err
			}
			pending := state.pending()
			if pending == nil || pending.Finding != report.Finding || plan.CheckName(report.Name) != plan.CheckName(pending.Check) {
				return nil, rpc.ErrInvalidCorrection
			}
			return state.record(scope, params, report.Reporter), nil
		})
	}
}
