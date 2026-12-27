package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func DiscardPlan(ctx context.Context, endpoint, credential string, params PlanDecisionParams) (PlanRevision, error) {
	return decidePlan(ctx, endpoint, credential, "plan.discard", "discarded", params)
}

func planDiscard(ctx context.Context, fields map[string]json.RawMessage, discard PlanDecider, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	return planDecision(ctx, fields, discard, started, id, false)
}
