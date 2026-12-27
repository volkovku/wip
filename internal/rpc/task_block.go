package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
	"uuid"
)

type TaskChange struct {
	TaskStartParams
	Reason string   `json:"reason,omitempty"`
	Report *Handoff `json:"report,omitempty"`
}
type TaskUpdate struct {
	StartResult
	TaskID   int64 `json:"task_id"`
	Revision int64 `json:"revision"`
	Version  int64 `json:"version"`
}
type TaskWriter func(context.Context, TaskChange, time.Time, json.RawMessage) (json.RawMessage, error)

func BlockTask(ctx context.Context, endpoint, credential string, params TaskChange) (TaskUpdate, error) {
	if ValidateReason(params.Reason) != nil {
		return TaskUpdate{}, ErrProtocol
	}
	return updateTask(ctx, endpoint, credential, "task.block", params)
}

func updateTask(ctx context.Context, endpoint, credential, method string, params TaskChange) (TaskUpdate, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID <= 0 || params.IfVersion != nil && *params.IfVersion <= 0 || params.Actor != "" && !ValidActor(params.Actor) {
		return TaskUpdate{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return TaskUpdate{}, err
	}
	var result TaskUpdate
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !validProjectID(result.ProjectID) || result.SessionID != session.String() || result.TaskID != params.TaskID || result.Revision <= 0 || result.Version <= 0 || params.IfVersion != nil && result.Version <= *params.IfVersion {
		return TaskUpdate{}, ErrProtocol
	}
	return result, nil
}
func taskBlock(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	var reason string
	if jsonv2.Unmarshal(fields["reason"], &reason) != nil || ValidateReason(reason) != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	delete(fields, "reason")
	return taskChange(ctx, fields, write, started, id, invocation, TaskChange{Reason: reason})
}
func taskChange(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64, change TaskChange) (json.RawMessage, *Error) {
	params, ok := taskParams(fields, invocation)
	if !ok {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	change.TaskStartParams = params
	result, err := write(ctx, change, started, id)
	return taskWriteResult(params, result, err)
}
