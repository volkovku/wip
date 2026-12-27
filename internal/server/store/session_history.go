package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

func History(db *sql.DB) rpc.HistoryReader {
	return func(ctx context.Context, params rpc.HistoryParams) (rpc.History, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.History{}, err
		}
		defer tx.Rollback()
		result := rpc.History{StartResult: rpc.StartResult{SessionID: params.SessionID}, TaskID: params.TaskID}
		err = tx.QueryRowContext(ctx, "SELECT project_id FROM sessions WHERE session_id=?", params.SessionID).Scan(&result.ProjectID)
		if err == sql.ErrNoRows {
			return result, rpc.ErrSessionNotFound
		}
		if err != nil {
			return result, err
		}
		if params.Commands {
			log, err := readInvocations(ctx, tx, params.SessionID, params.TaskID, &params.Before)
			result.Commands = &log
			return result, err
		}
		result.Events, err = readEvents(ctx, tx, params.SessionID, params.TaskID)
		return result, err
	}
}
