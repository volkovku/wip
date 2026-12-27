package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"
	"uuid"
)

type TaskStartParams struct {
	SessionID string `json:"session_id"`
	TaskID    int64  `json:"task_id"`
	Actor     string `json:"actor,omitempty"`
}

type TaskStarter func(context.Context, TaskStartParams, time.Time, json.RawMessage) (json.RawMessage, error)

func StartTask(ctx context.Context, endpoint, credential string, params TaskStartParams) (StepStartResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID <= 0 || params.Actor != "" && !ValidActor(params.Actor) {
		return StepStartResult{}, errors.New("invalid task parameters")
	}
	return callStepStart(ctx, endpoint, credential, "task.start", params, session.String(), &params.TaskID)
}

func taskStart(ctx context.Context, fields map[string]json.RawMessage, start TaskStarter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	var params TaskStartParams
	if len(fields) < 2 || len(fields) > 3 || !nonblank(fields["session_id"], &params.SessionID) || jsonv2.Unmarshal(fields["task_id"], &params.TaskID) != nil || params.TaskID <= 0 {
		return nil, invalid
	}
	session, err := uuid.Parse(params.SessionID)
	if err != nil {
		return nil, invalid
	}
	params.SessionID = session.String()
	params.Actor = "agent"
	if len(fields) == 3 && (jsonv2.Unmarshal(fields["actor"], &params.Actor) != nil || !ValidActor(params.Actor)) {
		return nil, invalid
	}
	if start == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(start(ctx, params, started, id))
}

var ErrApprovalRequired = errors.New("current plan needs approval. Run wip plan-preview")
var ErrTaskClaimed = errors.New("task already claimed. Check the current task before retrying")

func taskError(err error) *Error {
	switch {
	case errors.Is(err, ErrApprovalRequired):
		return &Error{CodeApprovalRequired, ErrApprovalRequired.Error()}
	case errors.Is(err, ErrTaskClaimed):
		return &Error{CodeTaskClaimed, ErrTaskClaimed.Error()}
	case errors.Is(err, ErrPlanNotFound):
		return &Error{CodePlanNotFound, "No plan"}
	default:
		return &Error{CodeInternalError, "Could not store step"}
	}
}
