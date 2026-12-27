package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func BlockTask(db *sql.DB, now func() time.Time) rpc.TaskWriter {
	return changeTask(db, now, "task-block", "task-blocked", func(ctx context.Context, tx *sql.Tx, params rpc.TaskChange, state taskState, scope *transitionScope) error {
		if state.blockReason != nil {
			return rpc.ErrAlreadyBlocked
		}
		scope.reason = &params.Reason
		_, err := tx.ExecContext(ctx, "INSERT INTO task_blocks(session_id,task_id,reason) VALUES (?,?,?)", params.SessionID, params.TaskID, params.Reason)
		return err
	})
}

type taskMutation func(context.Context, *sql.Tx, rpc.TaskChange, taskState, *transitionScope) error

func changeTask(db *sql.DB, now func() time.Time, command, kind string, apply taskMutation) rpc.TaskWriter {
	return func(ctx context.Context, params rpc.TaskChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, command, kind, func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			w, state, err := currentTask(ctx, tx, params.TaskStartParams)
			if err != nil {
				return nil, err
			}
			scope.invocation = params.InvocationID
			scope.TaskID = &params.TaskID
			scope.actor = &params.Actor
			scope.revision = &w.view.Revision
			if err := apply(ctx, tx, params, state, scope); err != nil {
				return nil, err
			}
			return &rpc.TaskUpdate{StartResult: w.view.StartResult, TaskID: params.TaskID, Revision: w.view.Revision}, nil
		})
	}
}
