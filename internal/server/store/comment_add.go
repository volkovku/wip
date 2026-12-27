package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func AddComment(db *sql.DB, now func() time.Time) rpc.NoteWriter {
	return addNote(db, now, "comment-add", "comment-added")
}

func addNote(db *sql.DB, now func() time.Time, command, kind string) rpc.NoteWriter {
	return func(ctx context.Context, params rpc.NoteParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, command, kind, func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			if params.TaskID != nil {
				var exists bool
				err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks WHERE session_id=? AND task_id=? AND NOT EXISTS (SELECT 1 FROM retired_tasks WHERE session_id=tasks.session_id AND task_id=tasks.task_id))`, params.SessionID, params.TaskID).Scan(&exists)
				if err != nil {
					return nil, err
				}
				if !exists {
					return nil, rpc.ErrTaskNotFound
				}
			}
			scope.TaskID = params.TaskID
			scope.actor = &params.Actor
			scope.text = &params.Text
			if params.Reason != "" {
				scope.reason = &params.Reason
			}
			return &rpc.NoteResult{StartResult: rpc.StartResult{SessionID: params.SessionID, ProjectID: scope.ProjectID}, TaskID: params.TaskID, RecordedAt: time.UnixMicro(at).UTC().Format(time.RFC3339Nano)}, nil
		})
	}
}
