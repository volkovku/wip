package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func DraftPlan(db *sql.DB, now func() time.Time) rpc.PlanDrafter {
	return func(ctx context.Context, session string, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, session, "plan-draft", "plan-drafted", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: session})
			if err != nil {
				return nil, err
			}
			if view.ActiveRevision != 0 {
				return nil, rpc.ErrStaleRevision
			}
			if view.Approval != "approved" {
				return nil, rpc.ErrApprovalRequired
			}
			var def plan.Definition
			if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
				return nil, err
			}
			return saveRevision(ctx, tx, scope, def, "plan.draft", rpc.PlanEdit{SessionID: session})
		})
	}
}
