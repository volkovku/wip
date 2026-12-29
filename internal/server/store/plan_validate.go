package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ValidatePlan(db *sql.DB) rpc.PlanValidator {
	return func(ctx context.Context, params rpc.PlanValidationParams) (rpc.PlanValidation, error) {
		if params.Markdown == nil {
			return validateStored(ctx, db, params.SessionID)
		}
		def, err := plan.Parse(*params.Markdown)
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
		return validationResult(def, rpc.PlanRevision{StartResult: revision.StartResult})
	}
}

func validateStored(ctx context.Context, db *sql.DB, session string) (rpc.PlanValidation, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return rpc.PlanValidation{}, err
	}
	defer tx.Rollback()
	view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: session})
	if err != nil {
		return rpc.PlanValidation{}, err
	}
	// A step can start on the approved plan after the draft removes its task.
	if view.ActiveRevision != 0 && !view.questions {
		if err := checkTasks(ctx, tx, session, view.definition); err != nil {
			return rpc.PlanValidation{}, err
		}
	}
	var def plan.Definition
	if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
		return rpc.PlanValidation{}, err
	}
	if err := loadDependencies(ctx, tx, session, view.Revision, &def); err != nil {
		return rpc.PlanValidation{}, err
	}
	result, err := validationResult(def, view.PlanRevision)
	result.Answers = view.answers
	return result, err
}

func validationResult(def plan.Definition, revision rpc.PlanRevision) (rpc.PlanValidation, error) {
	result := rpc.PlanValidation{
		StartResult:    revision.StartResult,
		Revision:       revision.Revision,
		Approval:       revision.Approval,
		ActiveRevision: revision.ActiveRevision,
		Status:         "ready",
		SessionChecks:  plan.RequiredChecks(def.Shared),
		Tasks:          make([]rpc.ValidationTask, 0, len(def.Tasks)),
	}
	if len(def.Questions) > 0 {
		result.Questions = def.Questions
		result.Status = "questions"
	}
	if def.Unmapped != "" {
		if len(def.Questions) == 0 {
			result.Status = "unresolved"
		}
		result.Unmapped = def.Unmapped
		result.Diagnostic = "Ask for explicit task IDs, then edit the export and reimport before approval."
		if revision.Revision != 0 {
			items, err := def.UnmappedItems()
			if err != nil {
				return rpc.PlanValidation{}, err
			}
			result.UnmappedItems = items
			result.Diagnostic = "Ask for explicit task IDs. Run criterion-map <item> --task-id <id> --revision <n> --session-id <id>, then validate the new revision."
		}
	}
	for _, task := range def.Tasks {
		detail := rpc.TaskDetail{Criteria: []rpc.Rule{}}
		if err := resultSections(&detail, task.Sections, false); err != nil {
			return rpc.PlanValidation{}, err
		}
		var requires []int64
		if revision.Revision != 0 {
			requires = task.Requires
		}
		result.Tasks = append(result.Tasks, rpc.ValidationTask{
			Requires: requires, TaskID: task.ID, Summary: task.Summary, Criteria: detail.Criteria,
			Checks: plan.RequiredChecks(task.Sections),
		})
	}
	return result, nil
}
