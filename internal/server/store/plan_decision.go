package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func decidePlan(db *sql.DB, now func() time.Time, command, kind, approval string, decisionTag *string) rpc.PlanDecider {
	return func(ctx context.Context, params rpc.PlanDecisionParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, command, kind, func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			current, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			if err != nil {
				return nil, err
			}
			if params.Revision > current.Revision {
				var exists bool
				if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plans WHERE session_id=? AND revision=?)", params.SessionID, params.Revision).Scan(&exists); err != nil {
					return nil, err
				}
				if exists {
					return nil, rpc.ErrStaleRevision
				}
				return nil, rpc.ErrRevisionNotFound
			}
			if params.Revision < current.Revision || approval == "discarded" && current.ActiveRevision == 0 || current.wasDraft && current.Approval == "approved" {
				return nil, rpc.ErrStaleRevision
			}
			if decisionTag != nil {
				displayed := plan.View{PlanRevision: current.PlanRevision, Reason: current.reason}
				if current.Approval != "pending" || displayed.DecisionTag() != *decisionTag {
					return nil, rpc.ErrStaleRevision
				}
			}
			var def plan.Definition
			if err := json.Unmarshal([]byte(current.definition), &def); err != nil {
				return nil, err
			}
			if approval == "approved" && len(def.Questions) > 0 {
				return nil, rpc.ErrQuestions
			}
			if approval == "approved" && def.Unmapped != "" {
				return nil, rpc.ErrUnmappedCriteria
			}
			if err := loadDependencies(ctx, tx, current.SessionID, current.Revision, &def); err != nil {
				return nil, err
			}
			if approval == "approved" && current.ActiveRevision != 0 {
				base, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: scope.SessionID, Revision: &current.ActiveRevision})
				if err != nil {
					return nil, err
				}
				var previous plan.Definition
				if err := json.Unmarshal([]byte(base.definition), &previous); err != nil {
					return nil, err
				}
				if err := reopenChangedTasks(ctx, tx, scope, previous, def); err != nil {
					return nil, err
				}
				if err := updateTasks(ctx, tx, scope.SessionID, current.definition); err != nil {
					return nil, err
				}
				current.ActiveRevision = 0
				for _, task := range def.Tasks {
					scope.editedTasks = append(scope.editedTasks, task.ID)
				}
			}
			current.Approval = approval
			if err := def.CheckSize(current.PlanRevision, params.Reason); err != nil {
				return nil, err
			}
			scope.actor = &params.Actor
			scope.revision = &params.Revision
			if approval == "rejected" {
				scope.reason = &params.Reason
			}
			return current.PlanRevision, nil
		})
	}
}
