package rpc

import (
	"context"
	"encoding/json"
)

func criterionList(ctx context.Context, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	return planList(ctx, "criterion.list", fields, read)
}
