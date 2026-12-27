package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ImportPlan(db *sql.DB, now func() time.Time) rpc.PlanImporter {
	return func(ctx context.Context, params rpc.PlanImportParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		definition, err := plan.Parse(params.Markdown)
		if err != nil {
			return nil, err
		}
		return transition(ctx, db, now, started, id, params.SessionID, "plan-import", "plan-imported", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			var revision int64
			if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(revision),0)+1 FROM plans WHERE session_id=?", params.SessionID).Scan(&revision); err != nil {
				return nil, err
			}
			if revision > 1 {
				if definition.Legacy {
					return nil, rpc.ErrLegacyPlan
				}
				var prior string
				if err := tx.QueryRowContext(ctx, "SELECT definition FROM plans WHERE session_id=? AND revision=?", params.SessionID, revision-1).Scan(&prior); err != nil {
					return nil, err
				}
				var previous plan.Definition
				if err := json.Unmarshal([]byte(prior), &previous); err != nil {
					return nil, err
				}
				imported := make(map[int64]bool)
				for _, task := range previous.Tasks {
					imported[task.ID] = task.ImportedClosed
				}
				for i, task := range definition.Tasks {
					definition.Tasks[i].ImportedClosed = imported[task.ID]
				}
			}
			if definition.Legacy {
				// A legacy checklist assigns consecutive IDs from 1. Its positions cannot identify existing tasks.
				var conflict bool
				err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE session_id=? AND task_id<=?)", params.SessionID, len(definition.Tasks)).Scan(&conflict)
				if err != nil {
					return nil, err
				}
				if conflict {
					return nil, rpc.ErrLegacyTaskConflict
				}
			}
			scope.revision = &revision
			result := rpc.PlanRevision{StartResult: rpc.StartResult{SessionID: params.SessionID, ProjectID: scope.ProjectID}, Revision: revision, Approval: "pending"}
			if err := definition.CheckSize(result, ""); err != nil {
				return nil, err
			}
			body, err := json.Marshal(definition)
			if err != nil {
				return nil, err
			}
			if err := updateTasks(ctx, tx, params.SessionID, string(body)); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO plans VALUES (?,?,?)", params.SessionID, revision, string(body)); err != nil {
				return nil, err
			}
			return result, nil
		})
	}
}

func updateTasks(ctx context.Context, tx *sql.Tx, session, definition string) error {
	const incoming = `WITH incoming AS (SELECT json_extract(value,'$.ID') AS task_id,json_extract(value,'$.ImportedClosed') AS closed FROM json_each(?,'$.Tasks')) `
	var reused, active bool
	err := tx.QueryRowContext(ctx, incoming+`SELECT
 EXISTS(SELECT 1 FROM retired_tasks WHERE session_id=? AND task_id IN (SELECT task_id FROM incoming)),
 EXISTS(SELECT 1 FROM steps JOIN tasks USING(session_id,task_id) WHERE session_id=? AND finished_at IS NULL AND task_id NOT IN (SELECT task_id FROM incoming))`, definition, session, session).Scan(&reused, &active)
	if err != nil {
		return err
	}
	if reused {
		return rpc.ErrRetiredTask
	}
	if active {
		return rpc.ErrActiveTask
	}
	_, err = tx.ExecContext(ctx, incoming+`INSERT OR IGNORE INTO retired_tasks(session_id,task_id)
 SELECT session_id,task_id FROM tasks WHERE session_id=? AND task_id NOT IN (SELECT task_id FROM incoming)`, definition, session)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, incoming+`INSERT OR IGNORE INTO tasks(session_id,task_id,state)
 SELECT ?,task_id,CASE WHEN closed THEN 'closed' ELSE 'open' END FROM incoming`, definition, session)
	return err
}
