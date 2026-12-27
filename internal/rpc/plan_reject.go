package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func RejectPlan(ctx context.Context, endpoint, credential string, params PlanDecisionParams) (PlanRevision, error) {
	return decidePlan(ctx, endpoint, credential, "plan.reject", "rejected", params)
}
func planReject(ctx context.Context, fields map[string]json.RawMessage, reject PlanDecider, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	return planDecision(ctx, fields, reject, started, id, true)
}
