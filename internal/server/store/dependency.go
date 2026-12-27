package store

import (
	"context"
	"database/sql"
	"slices"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func hasTask(def plan.Definition, id int64) bool {
	return slices.ContainsFunc(def.Tasks, func(task plan.Task) bool { return task.ID == id })
}

func updateDependencies(ctx context.Context, tx *sql.Tx, method string, p rpc.PlanEdit, revision int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO task_dependencies(session_id,revision,task_id,prerequisite_id)
 SELECT session_id,?,task_id,prerequisite_id FROM task_dependencies WHERE session_id=? AND revision=?`, revision, p.SessionID, revision-1)
	if err != nil {
		return err
	}
	switch method {
	case "task.delete":
		var linked bool
		err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM task_dependencies WHERE session_id=? AND revision=? AND (task_id=? OR prerequisite_id=?))", p.SessionID, revision, p.TaskID, p.TaskID).Scan(&linked)
		if linked {
			return rpc.ErrLinkedTask
		}
		return err
	case "dependency.remove":
		deleted, err := tx.ExecContext(ctx, "DELETE FROM task_dependencies WHERE session_id=? AND revision=? AND task_id=? AND prerequisite_id=?", p.SessionID, revision, p.TaskID, p.Requires)
		if err != nil {
			return err
		}
		count, err := deleted.RowsAffected()
		if err == nil && count == 0 {
			return rpc.ErrDependencyNotFound
		}
		return err
	case "dependency.add":
	default:
		return err
	}
	if p.TaskID == p.Requires {
		return rpc.ErrInvalidDependency
	}
	var duplicate, cycle bool
	err = tx.QueryRowContext(ctx, `WITH RECURSIVE reachable(id) AS (
 SELECT ?1 UNION SELECT prerequisite_id FROM task_dependencies JOIN reachable ON task_id=id WHERE session_id=?2 AND revision=?3)
 SELECT EXISTS(SELECT 1 FROM task_dependencies WHERE session_id=?2 AND revision=?3 AND task_id=?4 AND prerequisite_id=?1),
 EXISTS(SELECT 1 FROM reachable WHERE id=?4)`, p.Requires, p.SessionID, revision, p.TaskID).Scan(&duplicate, &cycle)
	if err != nil {
		return err
	}
	if duplicate {
		return rpc.ErrDuplicateDependency
	}
	if cycle {
		return rpc.ErrDependencyCycle
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO task_dependencies VALUES (?,?,?,?)", p.SessionID, revision, p.TaskID, p.Requires)
	return err
}
