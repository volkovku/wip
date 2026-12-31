package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func (w workflow) requireReady(ctx context.Context, tx *sql.Tx, review bool) error {
	if w.view.paused {
		return rpc.ErrSessionPaused
	}
	// Recording a review does not close the session.
	if review && w.testing == nil {
		w.checkpointBlocker = ""
	} else if !review && w.draft != nil && w.checkpointBlocker == "" {
		return fmt.Errorf("%w. Approve or discard draft revision %d", rpc.ErrSessionPending, w.draft.Revision)
	}
	next, err := w.recommend(ctx, tx)
	if err != nil {
		return err
	}
	if w.testing != nil && w.testing.Status != "closed" {
		return fmt.Errorf("%w. Complete %s before review", rpc.ErrSessionPending, w.testing.Summary)
	}
	if next.Action == "session-finish" || review && (next.Action == "step-finish" || next.Action == "review" || next.Action == "draft-decision") {
		return nil
	}
	return fmt.Errorf("%w. %s", rpc.ErrSessionPending, next.Reason)
}

func FinishSession(db *sql.DB, now func() time.Time) rpc.SessionWriter {
	return func(ctx context.Context, params rpc.SessionChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "session-finish", "session-finished", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			w, err := readWorkflow(ctx, tx, params.SessionID, 0)
			if err != nil {
				return nil, err
			}
			if err := w.requireReady(ctx, tx, false); err != nil {
				return nil, err
			}
			scope.invocation = params.InvocationID
			scope.actor = &params.Actor
			scope.revision = &w.view.Revision
			if _, err := tx.ExecContext(ctx, "UPDATE sessions SET finished_at=? WHERE session_id=?", at, params.SessionID); err != nil {
				return nil, err
			}
			return &rpc.SessionUpdate{StartResult: w.view.StartResult, State: "finished", FinishedAt: time.UnixMicro(at).UTC().Format(time.RFC3339Nano)}, nil
		})
	}
}
