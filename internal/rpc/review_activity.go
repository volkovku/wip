package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"
	"uuid"
)

var ErrInvalidCorrection = errors.New("invalid correction. Check the current review, findings and expected checks")
var ErrStaleReview = errors.New("stale review request. Check the current task review and source")

func submitActivity(ctx context.Context, endpoint, credential, method string, params ReviewActivityParams, revision int64) (ReviewActivityResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID != nil && *params.TaskID <= 0 {
		return ReviewActivityResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return ReviewActivityResult{}, err
	}
	var result ReviewActivityResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.Revision != revision || result.EventID <= 0 || params.TaskID != nil && !sameTask(result.TaskID, params.TaskID) || result.TaskID != nil && *result.TaskID <= 0 {
		return ReviewActivityResult{}, ErrProtocol
	}
	return result, nil
}

func writeActivity(ctx context.Context, fields map[string]json.RawMessage, write ReviewActivityWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	task := queryTaskID(fields)
	if session == "" || len(fields) != 2 && (len(fields) != 3 || task == nil) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, ReviewActivityParams{SessionID: session, TaskID: task, Report: fields["report"], InvocationID: invocation}, started, id))
}
