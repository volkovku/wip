package store

import (
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ApprovePlan(db *sql.DB, now func() time.Time) rpc.PlanDecider {
	return decidePlan(db, now, "plan-approve", "plan-approved", "approved")
}
