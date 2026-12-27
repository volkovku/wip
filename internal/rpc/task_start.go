package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"
)

type TaskStartParams struct {
	InvocationID int64  `json:"-"`
	SessionID    string `json:"session_id"`
	TaskID       int64  `json:"task_id"`
	IfVersion    *int64 `json:"if_version,omitempty"`
	Actor        string `json:"actor,omitempty"`
}

type TaskStarter func(context.Context, TaskStartParams, time.Time, json.RawMessage) (json.RawMessage, error)

func StartTask(ctx context.Context, endpoint, credential string, params TaskStartParams) (StepStartResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID <= 0 || params.IfVersion != nil && *params.IfVersion <= 0 || params.Actor != "" && !ValidActor(params.Actor) {
		return StepStartResult{}, errors.New("invalid task parameters")
	}
	return callStepStart(ctx, endpoint, credential, "task.start", params, session.String(), &params.TaskID)
}

func taskActor(fields map[string]json.RawMessage) *string {
	actor := "agent"
	if raw, ok := fields["actor"]; ok && (jsonv2.Unmarshal(raw, &actor) != nil || !ValidActor(actor)) {
		return nil
	}
	return &actor
}

func taskParams(fields map[string]json.RawMessage, invocation int64) (TaskStartParams, bool) {
	session := querySessionID(fields)
	task := queryTaskID(fields)
	actor := taskActor(fields)
	if session == "" || task == nil || actor == nil {
		return TaskStartParams{}, false
	}
	params := TaskStartParams{SessionID: session, TaskID: *task, Actor: *actor, InvocationID: invocation}
	for key, raw := range fields {
		switch key {
		case "session_id", "task_id", "actor":
		case "if_version":
			var version int64
			if jsonv2.Unmarshal(raw, &version) != nil || version <= 0 {
				return TaskStartParams{}, false
			}
			params.IfVersion = &version
		default:
			return TaskStartParams{}, false
		}
	}
	return params, true
}

func taskStart(ctx context.Context, fields map[string]json.RawMessage, start TaskStarter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	params, ok := taskParams(fields, invocation)
	if !ok {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if start == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := start(ctx, params, started, id)
	return taskWriteResult(params, result, err)
}

func taskWriteResult(params TaskStartParams, result json.RawMessage, err error) (json.RawMessage, *Error) {
	result, rejection := stepResult(result, err)
	if rejection != nil {
		switch rejection.Code {
		case CodeTaskEvidencePending, CodeTaskClaimed, CodeStaleTask, CodeTaskBlocked, CodeAlreadyBlocked, CodeNotBlocked, CodeTaskOpen:
			rejection.Message += fmt.Sprintf(". Run wip task-show %d --session-id %s", params.TaskID, params.SessionID)
		}
	}
	return result, rejection
}

var ErrApprovalRequired = errors.New("current plan needs approval. Run wip plan-preview")
var ErrTaskOpen = errors.New("task already open")
var ErrTaskClaimed = errors.New("task already claimed")
var ErrStaleTask = errors.New("task version changed")
var ErrTaskBlocked = errors.New("task blocked")

var ErrAlreadyBlocked = errors.New("task already manually blocked")
var ErrNotBlocked = errors.New("task has no manual block")
var ErrTaskTooLarge = errors.New("task details exceed 8 MiB")
var ErrTaskEvidencePending = errors.New("task evidence pending")

func taskError(err error) *Error {
	switch {
	case errors.Is(err, ErrApprovalRequired):
		return &Error{CodeApprovalRequired, ErrApprovalRequired.Error()}
	case errors.Is(err, ErrTaskOpen):
		return &Error{CodeTaskOpen, ErrTaskOpen.Error()}
	case errors.Is(err, ErrTaskClaimed):
		return &Error{CodeTaskClaimed, ErrTaskClaimed.Error()}
	case errors.Is(err, ErrStaleTask):
		return &Error{CodeStaleTask, ErrStaleTask.Error()}
	case errors.Is(err, ErrTaskBlocked):
		return &Error{CodeTaskBlocked, ErrTaskBlocked.Error()}
	case errors.Is(err, ErrAlreadyBlocked):
		return &Error{CodeAlreadyBlocked, ErrAlreadyBlocked.Error()}
	case errors.Is(err, ErrNotBlocked):
		return &Error{CodeNotBlocked, ErrNotBlocked.Error()}
	case errors.Is(err, ErrTaskTooLarge):
		return &Error{CodeTaskTooLarge, ErrTaskTooLarge.Error()}
	case errors.Is(err, ErrTaskEvidencePending):
		return &Error{CodeTaskEvidencePending, err.Error()}
	case errors.Is(err, ErrUnknownCriterion):
		return &Error{CodeInvalidParams, ErrUnknownCriterion.Error()}
	case errors.Is(err, ErrNoCheck):
		return &Error{CodeInvalidParams, ErrNoCheck.Error()}
	case errors.Is(err, ErrStaleRevision):
		return &Error{CodeStaleRevision, ErrStaleRevision.Error()}
	case errors.Is(err, ErrPlanNotFound):
		return &Error{CodePlanNotFound, "No plan"}
	default:
		return &Error{CodeInternalError, "Could not store step"}
	}
}
