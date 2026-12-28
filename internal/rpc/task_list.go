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
type Delivery struct {
	ReviewID    int64  `json:"review_id"`
	Destination string `json:"destination"`
	StepID      int64  `json:"step_id,omitempty"`
	Actor       string `json:"actor,omitempty"`
	StartedAt   string `json:"started_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	Outcome     string `json:"outcome,omitempty"`
	ElapsedUS   int64  `json:"elapsed_us"`
}

type TaskSummary struct {
	Delivery         *Delivery `json:"delivery,omitempty"`
	ReviewSuperseded bool      `json:"review_superseded,omitempty"`
	ReviewTask       bool      `json:"review_task,omitempty"`
	ReviewID         int64     `json:"review_id,omitempty"`
	Finding          int64     `json:"finding,omitempty"`
	ReviewTarget     int64     `json:"review_target,omitempty"`
	TaskID           int64     `json:"task_id"`
	Status           string    `json:"status"`
	Summary          string    `json:"summary"`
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
	if d := task.Delivery; d != nil {
		if task.ReviewTask || task.ReviewID != 0 || task.Finding != 0 || task.ReviewTarget != 0 || task.ReviewSuperseded || d.ReviewID <= 0 || !ValidActor(d.Destination) || d.ElapsedUS < 0 {
			return false
		}
		if d.StepID == 0 {
			return (task.Status == "open" || task.Status == "blocked") && d.Actor == "" && d.StartedAt == "" && d.FinishedAt == "" && d.Outcome == "" && d.ElapsedUS == 0
		}
		if d.StepID < 0 || !ValidActor(d.Actor) {
			return false
		}
		if _, ok := parseStamp(d.StartedAt); !ok {
			return false
		}
		if task.Status == "active" {
			return d.Outcome == "" && d.FinishedAt == ""
		}
		_, ok := parseStamp(d.FinishedAt)
		return ok && ValidOutcome(d.Outcome) && (task.Status == "closed" && d.Outcome == "succeeded" || task.Status == "open" && d.Outcome != "succeeded")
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
