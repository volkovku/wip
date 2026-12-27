package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func requirementEdit(ctx context.Context, fields map[string]json.RawMessage, write PlanEditor, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	return planEdit(ctx, "requirement.edit", fields, write, started, id, invocation)
}
