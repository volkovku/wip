package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ResumeSession(db *sql.DB, now func() time.Time) rpc.SessionWriter {
	return func(ctx context.Context, params rpc.SessionChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "session-resume", "session-resumed", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			scope.invocation = params.InvocationID
			scope.actor = &params.Actor

			result, err := tx.ExecContext(ctx, "DELETE FROM session_pauses WHERE session_id=?", params.SessionID)
			if err != nil {
				return nil, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n != 1 {
				return nil, rpc.ErrSessionNotPaused
			}
			return &rpc.SessionUpdate{StartResult: rpc.StartResult{SessionID: params.SessionID, ProjectID: scope.ProjectID}, State: "open"}, nil
		})
	}
}
