package store

import (
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ApprovePlan(db *sql.DB, now func() time.Time) rpc.PlanDecider {
	return decidePlan(db, now, "plan-approve", "plan-approved", "approved", nil)
}

// ApproveDisplayedPlan adds an optimistic decision check to the ordinary
// approval transaction. A second click cannot record a duplicate approval.
func ApproveDisplayedPlan(db *sql.DB, now func() time.Time, tag string) rpc.PlanDecider {
	return decidePlan(db, now, "plan-approve", "plan-approved", "approved", &tag)
}
