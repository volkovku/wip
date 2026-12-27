package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type TaskList struct {
	QueryIdentity
	Tasks []TaskSummary `json:"tasks"`
}
type TaskSummary struct {
	TaskID  int64  `json:"task_id"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

func GetTaskList(ctx context.Context, endpoint, credential, selector string) (TaskList, error) {
	id, err := uuid.Parse(selector)
	if err != nil {
		return TaskList{}, err
	}
	raw, err := call(ctx, endpoint, credential, "task.list", struct {
		SessionID string `json:"session_id"`
	}{selector})
	if err != nil {
		return TaskList{}, err
	}
	var result TaskList
	if len(object(raw)) != 5 || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(id.String()) || result.Revision == nil || result.Tasks == nil {
		return TaskList{}, ErrProtocol
	}
	for _, task := range result.Tasks {
		if !task.valid() {
			return TaskList{}, ErrProtocol
		}
	}
	return result, nil
}
func taskList(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.TaskList == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(methods.TaskList(ctx, id))
}
func (task TaskSummary) valid() bool {
	return task.TaskID > 0 && task.Summary != "" && (task.Status == "open" || task.Status == "closed" || task.Status == "active" || task.Status == "blocked")
}
