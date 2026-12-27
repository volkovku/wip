package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func decidePlan(db *sql.DB, now func() time.Time, command, kind, approval string) rpc.PlanDecider {
	return func(ctx context.Context, params rpc.PlanDecisionParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, command, kind, func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			current, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			if err != nil {
				return nil, err
			}
			if params.Revision > current.Revision {
				return nil, rpc.ErrRevisionNotFound
			}
			if params.Revision < current.Revision {
				return nil, rpc.ErrStaleRevision
			}
			var def plan.Definition
			if err := json.Unmarshal([]byte(current.definition), &def); err != nil {
				return nil, err
			}
			if approval == "approved" && def.Unmapped != "" {
				return nil, rpc.ErrUnmappedCriteria
			}
			if err := loadDependencies(ctx, tx, current.SessionID, current.Revision, &def); err != nil {
				return nil, err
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
