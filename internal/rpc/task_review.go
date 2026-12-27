package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
)

type TaskReview struct {
	Reporter       string    `json:"reporter"`
	Revision       int64     `json:"revision"`
	SourceRevision string    `json:"source_revision"`
	SourceDigest   string    `json:"source_digest"`
	Risk           string    `json:"risk,omitempty"`
	RequestID      int64     `json:"request_id,omitempty"`
	Decision       string    `json:"decision,omitempty"`
	Findings       *[]string `json:"findings,omitempty"`
}

type TaskReviewState struct {
	EventID int64      `json:"event_id"`
	Report  TaskReview `json:"report"`
}

type ReviewActivityParams struct {
	SessionID    string          `json:"session_id"`
	TaskID       *int64          `json:"task_id,omitempty"`
	Report       json.RawMessage `json:"report"`
	InvocationID int64           `json:"-"`
}

type ReviewActivityResult struct {
	StartResult
	TaskID   *int64 `json:"task_id,omitempty"`
	Revision int64  `json:"revision"`
	EventID  int64  `json:"event_id"`
}

type ReviewActivityWriter func(context.Context, ReviewActivityParams, time.Time, json.RawMessage) (json.RawMessage, error)

func ParseTaskReview(raw []byte) (TaskReview, error) {
	var report TaskReview
	if jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil || !ValidActor(report.Reporter) || report.Revision <= 0 || validatePlanText(report.SourceRevision, "source_revision") != nil || validatePlanText(report.SourceDigest, "source_digest") != nil {
		return TaskReview{}, ErrProtocol
	}
	fields := object(raw)
	if report.Risk != "" {
		if len(fields) != 5 || validatePlanText(report.Risk, "risk") != nil {
			return TaskReview{}, ErrProtocol
		}
		return report, nil
	}
	if len(fields) != 7 || report.RequestID <= 0 || report.Findings == nil || !validReviewDecision(report.Decision, *report.Findings) {
		return TaskReview{}, ErrProtocol
	}
	return report, nil
}

func SubmitTaskReview(ctx context.Context, endpoint, credential string, params ReviewActivityParams) (ReviewActivityResult, error) {
	report, err := ParseTaskReview(params.Report)
	if err != nil || params.TaskID == nil {
		return ReviewActivityResult{}, ErrProtocol
	}
	return submitActivity(ctx, endpoint, credential, "task.review", params, report.Revision)
}

func taskReview(ctx context.Context, fields map[string]json.RawMessage, write ReviewActivityWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	if _, err := ParseTaskReview(fields["report"]); err != nil || queryTaskID(fields) == nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	return writeActivity(ctx, fields, write, started, id, invocation)
}
