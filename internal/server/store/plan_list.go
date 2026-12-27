package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ListPlan(db *sql.DB) rpc.PlanLister {
	return func(ctx context.Context, method string, p rpc.PlanEdit) (rpc.PlanList, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.PlanList{}, err
		}
		defer tx.Rollback()
		view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: p.SessionID})
		if err != nil {
			return rpc.PlanList{}, err
		}
		var def plan.Definition
		if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
			return rpc.PlanList{}, err
		}
		if p.TaskID != 0 && !hasTask(def, p.TaskID) {
			return rpc.PlanList{}, rpc.ErrTaskNotFound
		}
		if method == "check.list" {
			sections, err := checkScope(&def, p.TaskID)
			if err != nil {
				return rpc.PlanList{}, err
			}
			names := plan.RequiredChecks(*sections)
			scope := "session"
			if p.TaskID != 0 {
				scope = "task"
			}
			return rpc.PlanList{PlanRevision: view.PlanRevision, Scope: scope, TaskID: p.TaskID, Checks: &names}, nil
		}
		if method == "example.list" {
			if err := restoreExamples(ctx, tx, p.SessionID, def); err != nil {
				return rpc.PlanList{}, err
			}
			entries := listExamples(def, p.TaskID)
			return rpc.PlanList{PlanRevision: view.PlanRevision, TaskID: p.TaskID, Examples: &entries}, nil
		}
		if method == "criterion.list" || method == "requirement.list" {
			if method == "criterion.list" {
				rules := listRules(def, p.TaskID, "Criterion")
				return rpc.PlanList{PlanRevision: view.PlanRevision, TaskID: p.TaskID, Criteria: &rules}, nil
			}
			rules := listRules(def, p.TaskID, "Requirement")
			return rpc.PlanList{PlanRevision: view.PlanRevision, TaskID: p.TaskID, Requirements: &rules}, nil
		}
		w, err := readWorkflow(ctx, tx, p.SessionID, 0)
		if err != nil {
			return rpc.PlanList{}, err
		}
		if w.identity.Revision == nil {
			return rpc.PlanList{}, rpc.ErrPlanNotFound
		}
		result := rpc.PlanList{PlanRevision: view.PlanRevision, TaskID: p.TaskID}
		states := map[int64]string{}
		for _, task := range def.Tasks {
			states[task.ID] = "open"
		}
		for _, task := range w.tasks {
			states[task.TaskID] = task.Status
		}
		rows, err := tx.QueryContext(ctx, "SELECT prerequisite_id FROM task_dependencies WHERE session_id=? AND revision=? AND task_id=? ORDER BY prerequisite_id", p.SessionID, view.Revision, p.TaskID)
		if err != nil {
			return result, err
		}
		defer rows.Close()
		items := []rpc.Prerequisite{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return result, err
			}
			items = append(items, rpc.Prerequisite{TaskID: id, Status: states[id]})
		}
		result.Prerequisites = &items
		return result, rows.Err()
	}
}
