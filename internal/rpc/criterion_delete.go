package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func criterionDelete(ctx context.Context, fields map[string]json.RawMessage, write PlanEditor, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	return planEdit(ctx, "criterion.delete", fields, write, started, id, invocation)
}
