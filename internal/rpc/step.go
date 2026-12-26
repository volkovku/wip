package rpc

import (
	"encoding/json"
	"errors"
)

func stepResult(result json.RawMessage, err error) (json.RawMessage, *Error) {
	switch {
	case err == nil:
		return result, nil
	case errors.Is(err, ErrSessionNotFound):
		return nil, &Error{CodeSessionNotFound, "session not found"}
	case errors.Is(err, ErrTaskNotFound):
		return nil, &Error{CodeTaskNotFound, "task not found"}
	case errors.Is(err, ErrStepNotFound):
		return nil, &Error{CodeStepNotFound, "step not found"}
	case errors.Is(err, ErrStepFinished):
		return nil, &Error{CodeStepFinished, "step already finished"}
	case errors.Is(err, ErrScopeClosed):
		return nil, &Error{CodeScopeClosed, "scope closed"}
	default:
		return nil, &Error{CodeInternalError, "Could not store step"}
	}
}

func (step StepIdentity) valid(session string) bool {
	return step.SessionID == session && validProjectID(step.ProjectID) && step.StepID > 0 && (step.TaskID == nil || *step.TaskID > 0)
}
