package rpc

import (
	"encoding/json"
	"errors"
)

func stepResult(result json.RawMessage, err error) (json.RawMessage, *Error) {
	switch {
	case err == nil:
		return result, nil
	case errors.Is(err, ErrCheckpointNotFound):
		return nil, &Error{CodeCheckpointNotFound, err.Error()}
	case errors.Is(err, ErrInvalidCheckpointPatch):
		return nil, &Error{CodeInvalidParams, err.Error()}
	case errors.Is(err, ErrStaleCheckpoint):
		return nil, &Error{CodeStaleCheckpoint, err.Error()}
	case errors.Is(err, ErrStaleSource):
		return nil, &Error{CodeStaleSource, err.Error()}
	case errors.Is(err, ErrSourceConflict):
		return nil, &Error{CodeSourceConflict, err.Error()}
	case errors.Is(err, ErrSessionNotFound):
		return nil, &Error{CodeSessionNotFound, "session not found"}
	case errors.Is(err, ErrTaskNotFound):
		return nil, &Error{CodeTaskNotFound, "task not found"}
	case errors.Is(err, ErrStepNotFound):
		return nil, &Error{CodeStepNotFound, "step not found"}
	case errors.Is(err, ErrStepFinished):
		return nil, &Error{CodeStepFinished, "step already finished"}
	case errors.Is(err, ErrInvalidCorrection):
		return nil, &Error{CodeInvalidCorrection, err.Error()}
	case errors.Is(err, ErrStaleReview):
		return nil, &Error{CodeStaleReview, err.Error()}
	case errors.Is(err, ErrSessionPending):
		return nil, &Error{CodeSessionPending, err.Error()}
	case errors.Is(err, ErrSessionPaused):
		return nil, &Error{CodeSessionPaused, ErrSessionPaused.Error()}
	case errors.Is(err, ErrSessionNotPaused):
		return nil, &Error{CodeSessionNotPaused, ErrSessionNotPaused.Error()}
	case errors.Is(err, ErrScopeClosed):
		return nil, &Error{CodeScopeClosed, "scope closed"}
	default:
		return nil, taskError(err)
	}
}

func (step StepIdentity) valid(session string) bool {
	return step.SessionID == session && validProjectID(step.ProjectID) && step.StepID > 0 && (step.TaskID == nil || *step.TaskID > 0)
}
