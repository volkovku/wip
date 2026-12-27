package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func ApprovePlan(ctx context.Context, endpoint, credential string, params PlanDecisionParams) (PlanRevision, error) {
	return decidePlan(ctx, endpoint, credential, "plan.approve", "approved", params)
}

func planApprove(ctx context.Context, fields map[string]json.RawMessage, approve PlanDecider, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	return planDecision(ctx, fields, approve, started, id, false)
}
