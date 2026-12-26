package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
	"uuid"

	"github.com/volkovku/wip/internal/rpc"
)

func StartSession(db *sql.DB) rpc.SessionStarter {
	return func(ctx context.Context, params rpc.StartParams, started time.Time) (json.RawMessage, error) {
		id := uuid.New().String()
		result, err := json.Marshal(rpc.StartResult{SessionID: id, ProjectID: params.ProjectID})
		if err != nil {
			return nil, err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, "INSERT INTO projects(project_id) VALUES (?) ON CONFLICT(project_id) DO NOTHING", params.ProjectID); err != nil {
			return nil, err
		}
		now := time.Now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(session_id,project_id,issue_kind,issue_value,branch,working_tree,started_at,last_activity_at)
VALUES (?,?,?,?,?,?,?,?)`, id, params.ProjectID, params.Issue.Kind, params.Issue.Value, params.Branch, params.WorkingTree, now.UnixMicro(), now.UnixMicro()); err != nil {
			return nil, err
		}
		finished := time.Now()
		var invocation int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO command_invocations(session_id,command,started_at,finished_at,duration_ms,origin,outcome,response_bytes)
VALUES (?,'session-start',?,?,?,'server','succeeded',?) RETURNING invocation_id`, id, started.UnixMicro(), finished.UnixMicro(), finished.Sub(started).Milliseconds(), len(result)).Scan(&invocation); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO events(session_id,invocation_id,recorded_at,kind)
VALUES (?,?,?,'session-started')`, id, invocation, now.UnixMicro()); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return result, nil
	}
}
