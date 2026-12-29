package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type TaskDetail struct {
	Corrections []CorrectionState `json:"corrections,omitempty"`
	TaskReview  *TaskReviewState  `json:"task_review,omitempty"`
	QueryIdentity
	TaskSummary
	Version            int64          `json:"version"`
	Details            string         `json:"details"`
	SharedRequirements []Rule         `json:"shared_requirements"`
	Requirements       []Rule         `json:"requirements"`
	Examples           *string        `json:"examples"`
	Criteria           []Rule         `json:"criteria"`
	SessionChecks      *string        `json:"session_checks"`
	Checks             *string        `json:"checks"`
	Claim              *Claim         `json:"claim"`
	BlockReason        *string        `json:"block_reason"`
	UnmetPrerequisites []int64        `json:"unmet_prerequisites"`
	Handoff            *Handoff       `json:"handoff"`
	LatestReports      []CheckSummary `json:"latest_reports,omitempty"`
}
type Rule struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}
type Claim struct {
	Actor  string `json:"actor"`
	StepID int64  `json:"step_id"`
}
type Handoff struct {
	Reporter      string   `json:"reporter"`
	Done          []string `json:"done"`
	Remaining     []string `json:"remaining"`
	Decisions     []string `json:"decisions"`
	Uncertainties []string `json:"uncertainties"`
}

func GetTaskShow(ctx context.Context, endpoint, credential, selector string, task int64) (TaskDetail, error) {
	id, err := uuid.Parse(selector)
	if err != nil || task <= 0 {
		return TaskDetail{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "task.show", struct {
		SessionID string `json:"session_id"`
		TaskID    int64  `json:"task_id"`
	}{selector, task})
	if err != nil {
		return TaskDetail{}, err
	}
	var result TaskDetail
	fields := object(raw)
	if fields["work"] != nil {
		delete(fields, "work")
	}
	if fields["delivery"] != nil {
		delete(fields, "delivery")
	}
	if fields["review_task"] != nil {
		for _, name := range []string{"review_task", "review_id", "finding", "review_target", "review_superseded", "review_attempt"} {
			delete(fields, name)
		}
	}
	if fields["task_review"] != nil {
		var review TaskReviewState
		if json.Unmarshal(fields["task_review"], &review) != nil || review.EventID <= 0 {
			return TaskDetail{}, ErrProtocol
		}
		if _, err := ParseTaskReview(object(fields["task_review"])["report"]); err != nil {
			return TaskDetail{}, ErrProtocol
		}
		delete(fields, "task_review")
	}
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !validCorrections(fields, result.Corrections, result.Revision) || len(fields) != 19 && (len(fields) != 20 || fields["latest_reports"] == nil) || !requiredValues(fields, "details") {
		return TaskDetail{}, ErrProtocol
	}
	for _, key := range []string{"examples", "session_checks", "checks", "claim", "block_reason", "handoff"} {
		if fields[key] == nil {
			return TaskDetail{}, ErrProtocol
		}
	}
	if fields["latest_reports"] != nil && (len(result.LatestReports) == 0 || !validSummaries(fields["latest_reports"], result.LatestReports, result.Criteria)) {
		return TaskDetail{}, ErrProtocol
	}
	if result.Handoff != nil {
		if _, err := ParseHandoff(fields["handoff"]); err != nil {
			return TaskDetail{}, ErrProtocol
		}
	}
	if result.BlockReason != nil && ValidateReason(*result.BlockReason) != nil {
		return TaskDetail{}, ErrProtocol
	}
	if !result.QueryIdentity.valid(id.String()) || result.Version <= 0 || result.Revision == nil || !result.TaskSummary.valid() || result.TaskID != task || !result.validDetail() {
		return TaskDetail{}, ErrProtocol
	}
	return result, nil
}
func (result TaskDetail) validDetail() bool {
	if result.SharedRequirements == nil || result.Requirements == nil || result.Criteria == nil || result.UnmetPrerequisites == nil {
		return false
	}
	if result.Status == "blocked" && result.BlockReason == nil && len(result.UnmetPrerequisites) == 0 {
		return false
	}
	if result.Claim != nil && (!ValidActor(result.Claim.Actor) || result.Claim.StepID <= 0) {
		return false
	}
	if result.ReviewTask && result.Claim != nil || result.Status == "active" && !result.ReviewTask && result.Claim == nil || result.Status == "open" && result.Claim != nil {
		return false
	}

	for _, rules := range [][]Rule{result.SharedRequirements, result.Requirements, result.Criteria} {
		for _, rule := range rules {
			if rule.ID <= 0 || rule.Text == "" {
				return false
			}
		}
	}
	for _, id := range result.UnmetPrerequisites {
		if id <= 0 {
			return false
		}
	}
	return true
}
func taskShow(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	task := queryTaskID(fields)
	if len(fields) != 2 || id == "" || task == nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.TaskShow == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := methods.TaskShow(ctx, id, *task)
	return timedResult(ctx, result, err)
}
func queryTaskID(fields map[string]json.RawMessage) *int64 {
	return positiveID(fields["task_id"])
}

func positiveID(raw json.RawMessage) *int64 {
	var task int64
	if jsonv2.Unmarshal(raw, &task) != nil || task <= 0 {
		return nil
	}
	return &task
}
