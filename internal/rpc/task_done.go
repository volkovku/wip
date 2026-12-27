package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func CompleteTask(ctx context.Context, endpoint, credential string, params TaskChange) (TaskUpdate, error) {
	if params.Reason != "" || params.Report != nil {
		return TaskUpdate{}, ErrProtocol
	}
	return updateTask(ctx, endpoint, credential, "task.done", params)
}
func taskDone(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	return taskChange(ctx, fields, write, started, id, invocation, TaskChange{})
}
