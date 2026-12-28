package store

import (
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func DiscardPlan(db *sql.DB, now func() time.Time) rpc.PlanDecider {
	return decidePlan(db, now, "plan-discard", "plan-discarded", "discarded", nil)
}
