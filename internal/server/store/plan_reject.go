package store

import (
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func RejectPlan(db *sql.DB, now func() time.Time) rpc.PlanDecider {
	return decidePlan(db, now, "plan-reject", "plan-rejected", "rejected", nil)
}
