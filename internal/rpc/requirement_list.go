package rpc

import (
	"context"
	"encoding/json"
)

func requirementList(ctx context.Context, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	return planList(ctx, "requirement.list", fields, read)
}
