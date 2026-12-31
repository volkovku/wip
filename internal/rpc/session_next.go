package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type QueryIdentity struct {
	StartResult
	Revision *int64  `json:"revision"`
	Approval *string `json:"approval"`
}
type SessionNext struct {
	TestingTask   *TaskSummary      `json:"testing_task,omitempty"`
	DeliveryTask  *TaskSummary      `json:"delivery_task,omitempty"`
	ReviewTaskID  int64             `json:"review_task_id,omitempty"`
	ReviewAttempt *ReviewAttempt    `json:"review_attempt,omitempty"`
	Draft         *PlanDraft        `json:"draft,omitempty"`
	Corrections   []CorrectionState `json:"corrections,omitempty"`
	QueryIdentity
	Goal      string  `json:"goal"`
	Completed int     `json:"completed"`
	Total     int     `json:"total"`
	Action    string  `json:"action"`
	Actor     string  `json:"actor"`
	Reason    string  `json:"reason"`
	TaskID    *int64  `json:"task_id"`
	Summary   *string `json:"summary"`
}

func GetSessionNext(ctx context.Context, endpoint, credential, selector string) (SessionNext, error) {
	id, err := uuid.Parse(selector)
	if err != nil {
		return SessionNext{}, err
	}
	raw, err := call(ctx, endpoint, credential, "session.next", struct {
		SessionID string `json:"session_id"`
	}{selector})
	if err != nil {
		return SessionNext{}, err
	}
	var result SessionNext
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.Goal == "" || !result.validNext(raw, id.String()) {
		return SessionNext{}, ErrProtocol
	}
	return result, nil
}

func (result SessionNext) validNext(raw json.RawMessage, id string) bool {
	fields := object(raw)
	if fields["review_attempt"] != nil {
		delete(fields, "review_attempt")
		if result.ReviewAttempt == nil || result.ReviewTaskID == 0 || !result.ReviewAttempt.valid("active", result.Action == "correct") {
			return false
		}
	}
	if !validTestingTask(fields, result.TestingTask, result.Action, result.Completed, result.Total) || !validReviewTaskID(fields, result.ReviewTaskID, result.Action, result.Completed, result.Total) ||
		!validDeliveryTask(fields, result.DeliveryTask, result.Action, result.Completed, result.Total) {
		return false
	}
	if !validDraft(fields, result.Draft, result.Revision, result.Approval) || !validCorrections(fields, result.Corrections, result.Revision) || len(fields) != 12 || !requiredValues(fields, "completed", "total") || fields["revision"] == nil || fields["approval"] == nil || fields["task_id"] == nil || fields["summary"] == nil {
		return false
	}
	if !result.valid(id) || result.Completed < 0 || result.Total < result.Completed || !ValidActor(result.Actor) || result.Reason == "" {
		return false
	}
	if !validDecision(result.Revision, result.Approval, result.Draft, result.Action, result.Total, result.Completed, result.ReviewTaskID, result.DeliveryTask, result.TestingTask) || !result.validTask() || result.Action == "draft-decision" && result.Draft == nil {
		return false
	}
	return true
}
func (result SessionNext) validTask() bool {
	if !validNextTaskID(result.Action, result.TaskID) {
		return false
	}
	return result.Summary == nil && result.TaskID == nil || result.Summary != nil && result.TaskID != nil && *result.Summary != ""
}

func validNextTaskID(action string, task *int64) bool {
	if action == "start" || action == "resume" || action == "continue" || action == "task-review" {
		return task != nil && *task > 0
	}
	return task == nil
}
func sessionNext(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Next == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := methods.Next(ctx, id)
	return timedResult(ctx, result, err)
}
