package rpc

import (
	"context"
	"encoding/json"
)

func dependencyList(ctx context.Context, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	return planList(ctx, "dependency.list", fields, read)
}
