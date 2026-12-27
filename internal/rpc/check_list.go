package rpc

import (
	"context"
	"encoding/json"
)

func checkList(ctx context.Context, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	return planList(ctx, "check.list", fields, read)
}
