package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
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
			return importRevision(ctx, tx, scope, definition)
		})
	}
}

func importRevision(ctx context.Context, tx *sql.Tx, scope *transitionScope, definition plan.Definition) (rpc.PlanRevision, error) {
	var revision int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(revision),0)+1 FROM plans WHERE session_id=?", scope.SessionID).Scan(&revision); err != nil {
		return rpc.PlanRevision{}, err
	}
	if revision == 1 && len(definition.Tasks) == 0 && len(definition.Questions) == 0 {
		return rpc.PlanRevision{}, rpc.ErrInvalidPlan
	}
	if revision > 1 && definition.Legacy {
		return rpc.PlanRevision{}, rpc.ErrLegacyPlan
	}
	if definition.Legacy {
		// A legacy checklist assigns consecutive IDs from 1. Its positions cannot identify existing tasks.
		var conflict bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE session_id=? AND task_id<=?)", scope.SessionID, len(definition.Tasks)).Scan(&conflict)
		if err != nil {
			return rpc.PlanRevision{}, err
		}
		if conflict {
			return rpc.PlanRevision{}, rpc.ErrLegacyTaskConflict
		}
	}
	return saveRevision(ctx, tx, scope, definition, "plan.import", rpc.PlanEdit{})
}

const incoming = `WITH incoming AS (SELECT json_extract(value,'$.ID') AS task_id,json_extract(value,'$.ImportedClosed') AS closed FROM json_each(?,'$.Tasks') WHERE type='object') `

func checkTasks(ctx context.Context, tx *sql.Tx, session, definition string) error {
	// Preserve retired-ID precedence and name the lowest conflicting ID.
	var reused, active sql.NullInt64
	err := tx.QueryRowContext(ctx, incoming+`SELECT
 (SELECT min(task_id) FROM retired_tasks WHERE session_id=? AND task_id IN (SELECT task_id FROM incoming)),
 (SELECT min(task_id) FROM steps JOIN tasks USING(session_id,task_id) WHERE session_id=? AND finished_at IS NULL AND task_id NOT IN (SELECT task_id FROM incoming) AND task_id NOT IN (SELECT task_id FROM retired_tasks WHERE session_id=steps.session_id))`, definition, session, session).Scan(&reused, &active)
	if err != nil {
		return err
	}
	if reused.Valid {
		return rpc.PlanIssue{Location: fmt.Sprintf("Task %d", reused.Int64), Err: rpc.ErrRetiredTask}
	}
	if active.Valid {
		return rpc.PlanIssue{Location: fmt.Sprintf("Task %d", active.Int64), Err: rpc.ErrActiveTask}
	}
	return nil
}

func updateTasks(ctx context.Context, tx *sql.Tx, session, definition string) error {
	if err := checkTasks(ctx, tx, session, definition); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, incoming+`INSERT OR IGNORE INTO retired_tasks(session_id,task_id)
 SELECT session_id,task_id FROM tasks WHERE session_id=? AND task_id NOT IN (SELECT task_id FROM incoming)`, definition, session)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, incoming+`INSERT OR IGNORE INTO tasks(session_id,task_id,state)
 SELECT ?,task_id,CASE WHEN closed THEN 'closed' ELSE 'open' END FROM incoming`, definition, session)
	return err
}
