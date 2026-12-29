package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func hasTask(def plan.Definition, id int64) bool {
	return slices.ContainsFunc(def.Tasks, func(task plan.Task) bool { return task.ID == id })
}

type dependencyReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadDependencies(ctx context.Context, db dependencyReader, session string, revision int64, def *plan.Definition) error {
	rows, err := db.QueryContext(ctx, "SELECT task_id,prerequisite_id FROM task_dependencies WHERE session_id=? AND revision=? ORDER BY task_id,prerequisite_id", session, revision)
	if err != nil {
		return err
	}
	defer rows.Close()
	tasks := make(map[int64]*plan.Task, len(def.Tasks))
	for i := range def.Tasks {
		task := &def.Tasks[i]
		task.Requires = nil
		tasks[task.ID] = task
	}
	for rows.Next() {
		var id, required int64
		if err := rows.Scan(&id, &required); err != nil {
			return err
		}
		if task := tasks[id]; task != nil {
			task.Requires = append(task.Requires, required)
		}
	}
	return rows.Err()
}

func updateDependencies(ctx context.Context, tx *sql.Tx, method string, p rpc.PlanEdit, revision, previous int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO task_dependencies(session_id,revision,task_id,prerequisite_id)
 SELECT session_id,?,task_id,prerequisite_id FROM task_dependencies WHERE session_id=? AND revision=?`, revision, p.SessionID, previous)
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
	case "task.add":
		if p.Requires == 0 {
			return nil
		}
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

// A questions-only proposal pauses task planning. Skip those rounds and
// discarded branches, but respect an ordinary empty plan or removed edges.
func priorTaskPlan(ctx context.Context, tx *sql.Tx, current planView) (planView, error) {
	var revision int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce(max(p.revision),0) FROM plans p
 WHERE p.session_id=? AND p.revision<? AND `+currentPlan+`
 AND (coalesce(json_array_length(p.definition,'$.Questions'),0)=0 OR json_array_length(p.definition,'$.Tasks')>0)`, current.SessionID, current.Revision).Scan(&revision)
	if err != nil || revision == 0 {
		return current, err
	}
	return loadPlan(ctx, tx, rpc.PlanSelector{SessionID: current.SessionID, Revision: &revision})
}

// A missing Requires section keeps the previous edges of a retained task.
// Explicit lists replace that task's prerequisites. Check the entire graph
// before inserting any edge so forward references work in either order.
func importDependencies(ctx context.Context, tx *sql.Tx, result rpc.PlanRevision, prior int64, def *plan.Definition) error {
	previous := plan.Definition{Tasks: slices.Clone(def.Tasks)}
	if prior > 0 {
		if err := loadDependencies(ctx, tx, result.SessionID, prior, &previous); err != nil {
			return err
		}
	}
	pending := make(map[int64]int, len(def.Tasks))
	dependents := map[int64][]int64{}
	var ready []int64
	for i := range def.Tasks {
		task := &def.Tasks[i]
		if task.Requires == nil {
			task.Requires = previous.Tasks[i].Requires
		}
		pending[task.ID] = len(task.Requires)
		if len(task.Requires) == 0 {
			ready = append(ready, task.ID)
		}
	}
	for _, task := range def.Tasks {
		for _, id := range task.Requires {
			if id == task.ID {
				return rpc.PlanIssue{Location: fmt.Sprintf("Task %d Requires", task.ID), Err: rpc.ErrInvalidDependency}
			}
			if _, ok := pending[id]; !ok {
				return rpc.PlanIssue{Location: fmt.Sprintf("Task %d Requires Task %d", task.ID, id), Err: rpc.ErrTaskNotFound}
			}
			dependents[id] = append(dependents[id], task.ID)
		}
	}
	for i := 0; i < len(ready); i++ {
		for _, id := range dependents[ready[i]] {
			pending[id]--
			if pending[id] == 0 {
				ready = append(ready, id)
			}
		}
	}
	if len(ready) != len(def.Tasks) {
		return rpc.PlanIssue{Location: "Requires", Err: rpc.ErrDependencyCycle}
	}
	for _, task := range def.Tasks {
		for _, id := range task.Requires {
			if _, err := tx.ExecContext(ctx, "INSERT INTO task_dependencies VALUES (?,?,?,?)", result.SessionID, result.Revision, task.ID, id); err != nil {
				return err
			}
		}
	}
	return nil
}
