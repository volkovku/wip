package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func PlanScope(db *sql.DB) rpc.PlanScopeReader {
	return func(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanScope, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.PlanScope{}, err
		}
		defer tx.Rollback()
		var view planView
		var draft *rpc.PlanDraft
		if selector.Revision == nil {
			view, draft, err = loadWorkflowPlan(ctx, tx, selector.SessionID)
			if draft != nil {
				draft.Reason = ""
			}
		} else {
			view, err = loadPlan(ctx, tx, selector)
		}
		if err != nil {
			return rpc.PlanScope{}, err
		}
		var def struct {
			Goal, Context string
			Questions     []rpc.Question
			Shared        []plan.Section
		}
		if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
			return rpc.PlanScope{}, err
		}
		result := rpc.PlanScope{
			PlanRevision:       view.PlanRevision,
			Draft:              draft,
			Goal:               def.Goal,
			Questions:          def.Questions,
			Answers:            view.answers,
			Description:        def.Context,
			SharedRequirements: []rpc.Rule{},
			SessionChecks:      plan.RequiredChecks(def.Shared),
		}
		for _, requirement := range listRules(plan.Definition{Shared: def.Shared}, 0, "Requirement") {
			result.SharedRequirements = append(result.SharedRequirements, requirement.Rule)
		}
		return result, nil
	}
}
