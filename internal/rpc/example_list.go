package rpc

import (
	"context"
	"encoding/json"
)

func exampleList(ctx context.Context, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	return planList(ctx, "example.list", fields, read)
}
