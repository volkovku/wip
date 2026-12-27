package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func AddCorrections(db *sql.DB, now func() time.Time) rpc.ReviewActivityWriter {
	return func(ctx context.Context, params rpc.ReviewActivityParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "correction-add", "correction-add", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			batch, err := rpc.ParseCorrectionBatch(params.Report)
			if err != nil {
				return nil, err
			}
			state, err := currentFindings(ctx, tx, params.SessionID, batch.Revision, batch.ReviewID)
			if err != nil {
				return nil, err
			}
			if state.items != nil || len(batch.Corrections) != len(state.findings) {
				return nil, rpc.ErrInvalidCorrection
			}
			seen := map[int64]bool{}
			for _, item := range batch.Corrections {
				if item.Finding > int64(len(state.findings)) || seen[item.Finding] {
					return nil, rpc.ErrInvalidCorrection
				}
				seen[item.Finding] = true
			}
			return state.record(scope, params, batch.Reporter), nil
		})
	}
}
