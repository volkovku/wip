package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// An immediate transaction serializes the scope check, change and history with competing writers.
func transition(ctx context.Context, db *sql.DB, now func() time.Time, started time.Time, id json.RawMessage, session, command, kind string, change func(*sql.Tx, *rpc.StepIdentity, int64) (any, error)) (json.RawMessage, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	step := rpc.StepIdentity{SessionID: session}
	var finished sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT project_id,finished_at FROM sessions WHERE session_id=?", session).Scan(&step.ProjectID, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, rpc.ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	if finished.Valid {
		return nil, rpc.ErrScopeClosed
	}
	at := now().UnixMicro()
	payload, err := change(tx, &step, at)
	if err != nil {
		return nil, err
	}
	result, err := json.Marshal(payload)
	if err != nil || !rpc.ResultFits(id, result) {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET last_activity_at=max(last_activity_at,?) WHERE session_id=?", at, session); err != nil {
		return nil, err
	}
	end := now()
	var invocation int64
	err = tx.QueryRowContext(ctx, `INSERT INTO command_invocations(session_id,task_id,step_id,command,started_at,finished_at,duration_ms,origin,outcome,response_bytes)
 VALUES (?,?,?,?,?,?,?,'server','succeeded',?) RETURNING invocation_id`, session, step.TaskID, step.StepID, command, started.UnixMicro(), end.UnixMicro(), end.Sub(started).Milliseconds(), len(result)).Scan(&invocation)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,step_id,invocation_id,recorded_at,kind) VALUES (?,?,?,?,?,?)`, session, step.TaskID, step.StepID, invocation, at, kind)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
