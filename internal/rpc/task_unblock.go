package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func UnblockTask(ctx context.Context, endpoint, credential string, params TaskChange) (TaskUpdate, error) {
	if params.Reason != "" {
		return TaskUpdate{}, ErrProtocol
	}
	return updateTask(ctx, endpoint, credential, "task.unblock", params)
}
func taskUnblock(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	return taskChange(ctx, fields, write, started, id, invocation, TaskChange{})
}
