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
	ReviewSuperseded bool   `json:"review_superseded,omitempty"`
	ReviewTask       bool   `json:"review_task,omitempty"`
	ReviewID         int64  `json:"review_id,omitempty"`
	Finding          int64  `json:"finding,omitempty"`
	ReviewTarget     int64  `json:"review_target,omitempty"`
	TaskID           int64  `json:"task_id"`
	Status           string `json:"status"`
	Summary          string `json:"summary"`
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
	if task.TaskID <= 0 || task.Summary == "" {
		return false
	}
	if task.ReviewTask {
		if task.ReviewID < 0 || task.Finding < 0 || task.ReviewTarget < 0 || task.ReviewTarget == task.TaskID || task.Status != "open" && task.Status != "closed" {
			return false
		}
		if task.ReviewSuperseded {
			return task.Status == "closed" && task.ReviewTarget > 0 && task.Finding == 0 && task.ReviewID == 0
		}
		return (task.Finding > 0 || task.Status == "closed") == (task.ReviewID > 0)
	}
	if task.ReviewID != 0 || task.Finding != 0 || task.ReviewTarget != 0 || task.ReviewSuperseded {
		return false
	}
	return task.Status == "open" || task.Status == "closed" || task.Status == "active" || task.Status == "blocked"
}
