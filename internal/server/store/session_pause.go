package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func PauseSession(db *sql.DB, now func() time.Time) rpc.SessionWriter {
	return func(ctx context.Context, params rpc.SessionChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "session-pause", "session-paused", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			scope.invocation = params.InvocationID
			scope.actor = &params.Actor
			if params.Reason != "" {
				scope.reason = &params.Reason
			}
			result, err := tx.ExecContext(ctx, "INSERT INTO session_pauses(session_id,reason) VALUES (?,?) ON CONFLICT(session_id) DO NOTHING", params.SessionID, scope.reason)
			if err != nil {
				return nil, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n != 1 {
				return nil, rpc.ErrSessionPaused
			}
			return &rpc.SessionUpdate{StartResult: rpc.StartResult{SessionID: params.SessionID, ProjectID: scope.ProjectID}, State: "paused"}, nil
		})
	}
}
