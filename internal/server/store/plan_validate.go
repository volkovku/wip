package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ValidatePlan(db *sql.DB) rpc.PlanValidator {
	return func(ctx context.Context, params rpc.PlanImportParams) (rpc.PlanValidation, error) {
		def, err := plan.Parse(params.Markdown)
		if err != nil {
			return rpc.PlanValidation{}, err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.PlanValidation{}, err
		}
		defer tx.Rollback()
		scope, _, err := openTransitionScope(ctx, tx, params.SessionID)
		if err != nil {
			return rpc.PlanValidation{}, err
		}
		// Exercise the real revision checks, including inherited dependencies.
		// Roll back the candidate before returning any result to the dispatcher.
		revision, err := importRevision(ctx, tx, &scope, def)
		if err != nil {
			return rpc.PlanValidation{}, err
		}
		if err := tx.Rollback(); err != nil {
			return rpc.PlanValidation{}, err
		}
		result := rpc.PlanValidation{
			StartResult:   revision.StartResult,
			Status:        "ready",
			SessionChecks: plan.RequiredChecks(def.Shared),
			Tasks:         make([]rpc.ValidationTask, 0, len(def.Tasks)),
		}
		if def.Unmapped != "" {
			result.Status = "unresolved"
			result.Unmapped = def.Unmapped
			result.Diagnostic = "Ask for explicit task IDs, then edit the export and reimport before approval."
		}
		for _, task := range def.Tasks {
			detail := rpc.TaskDetail{Criteria: []rpc.Rule{}}
			if err := resultSections(&detail, task.Sections, false); err != nil {
				return rpc.PlanValidation{}, err
			}
			result.Tasks = append(result.Tasks, rpc.ValidationTask{
				TaskID: task.ID, Summary: task.Summary, Criteria: detail.Criteria,
				Checks: plan.RequiredChecks(task.Sections),
			})
		}
		return result, nil
	}
}
