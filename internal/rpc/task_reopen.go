package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
)

func ReopenTask(ctx context.Context, endpoint, credential string, params TaskChange) (TaskUpdate, error) {
	if params.Report != nil || ValidateReason(params.Reason) != nil {
		return TaskUpdate{}, ErrProtocol
	}
	return updateTask(ctx, endpoint, credential, "task.reopen", params)
}

func taskReopen(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	var reason string
	if jsonv2.Unmarshal(fields["reason"], &reason) != nil || ValidateReason(reason) != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	delete(fields, "reason")
	return taskChange(ctx, fields, write, started, id, invocation, TaskChange{Reason: reason})
}
