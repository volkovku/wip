package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"
	"uuid"

	jsonv2 "encoding/json/v2"
)

type StepStartParams struct {
	TestingTask  *int64 `json:"testing_task,omitempty"`
	DeliveryTask *int64 `json:"delivery_task,omitempty"`
	ReviewTask   *int64 `json:"review_task,omitempty"`
	Actor        string `json:"actor,omitempty"`
	SessionID    string `json:"session_id"`
	Name         string `json:"name"`
	TaskID       *int64 `json:"task_id,omitempty"`
}

type StepIdentity struct {
	SessionID string `json:"session_id"`
	ProjectID string `json:"project_id"`
	StepID    int64  `json:"step_id"`
	TaskID    *int64 `json:"task_id"`
}

type StepStartResult struct {
	StepIdentity
	StartedAt string `json:"started_at"`
}

type StepStarter func(context.Context, StepStartParams, time.Time, json.RawMessage) (json.RawMessage, error)

var ErrTaskNotFound = errors.New("task not found")
var ErrScopeClosed = errors.New("scope closed")

func ValidStepName(name string) bool {
	return utf8.ValidString(name) && validProjectID(name)
}

func ValidReviewActor(actor string) bool {
	return actor == "tdd" || actor == "review"
}

func StartStep(ctx context.Context, endpoint, credential string, params StepStartParams) (StepStartResult, error) {
	id, err := uuid.Parse(params.SessionID)
	if err != nil || !ValidStepName(params.Name) || params.TaskID != nil && *params.TaskID <= 0 ||
		params.DeliveryTask != nil && (*params.DeliveryTask <= 0 || params.TaskID != nil || !ValidActor(params.Actor)) ||
		params.ReviewTask != nil && (*params.ReviewTask <= 0 || params.TaskID != nil || params.DeliveryTask != nil || !ValidReviewActor(params.Actor)) ||
		params.TestingTask != nil && (*params.TestingTask <= 0 || params.TaskID != nil || params.DeliveryTask != nil || params.ReviewTask != nil || params.Actor != "tdd") ||
		params.DeliveryTask == nil && params.ReviewTask == nil && params.TestingTask == nil && params.Actor != "" {
		return StepStartResult{}, errors.New("invalid step parameters")
	}
	task := params.TaskID
	if params.TestingTask != nil {
		task = params.TestingTask
	}
	if params.ReviewTask != nil {
		task = params.ReviewTask
	}
	if params.DeliveryTask != nil {
		task = params.DeliveryTask
	}
	return callStepStart(ctx, endpoint, credential, "step.start", params, id.String(), task)
}

func callStepStart(ctx context.Context, endpoint, credential, method string, params any, session string, taskID *int64) (StepStartResult, error) {
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return StepStartResult{}, err
	}
	var result StepStartResult
	if len(object(raw)) != 5 || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil ||
		!result.valid(session) ||
		(taskID == nil) != (result.TaskID == nil) || taskID != nil && *taskID != *result.TaskID {
		return StepStartResult{}, ErrProtocol
	}
	if _, ok := parseStamp(result.StartedAt); !ok {
		return StepStartResult{}, ErrProtocol
	}
	return result, nil
}

func stepStart(ctx context.Context, fields map[string]json.RawMessage, start StepStarter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	var params StepStartParams
	if jsonv2.Unmarshal(fields["session_id"], &params.SessionID) != nil ||
		jsonv2.Unmarshal(fields["name"], &params.Name) != nil || !ValidStepName(params.Name) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	selector, err := uuid.Parse(params.SessionID)
	if err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	params.SessionID = selector.String()
	if len(fields) == 4 && fields["testing_task"] != nil {
		params.TestingTask = positiveID(fields["testing_task"])
		if params.TestingTask == nil || jsonv2.Unmarshal(fields["actor"], &params.Actor) != nil || params.Actor != "tdd" {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
	} else if len(fields) == 4 && fields["review_task"] != nil {
		params.ReviewTask = positiveID(fields["review_task"])
		if params.ReviewTask == nil || jsonv2.Unmarshal(fields["actor"], &params.Actor) != nil || !ValidReviewActor(params.Actor) {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
	} else if len(fields) == 4 {
		params.DeliveryTask = positiveID(fields["delivery_task"])
		if params.DeliveryTask == nil || jsonv2.Unmarshal(fields["actor"], &params.Actor) != nil || !ValidActor(params.Actor) {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
	} else if len(fields) == 3 {
		if jsonv2.Unmarshal(fields["task_id"], &params.TaskID) != nil || params.TaskID == nil || *params.TaskID <= 0 {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
	} else if len(fields) != 2 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if start == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(start(ctx, params, started, id))
}
