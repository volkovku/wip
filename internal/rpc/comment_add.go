package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
	"uuid"
)

type NoteParams struct {
	Reason    string `json:"reason,omitempty"`
	SessionID string `json:"session_id"`
	TaskID    *int64 `json:"task_id,omitempty"`
	Actor     string `json:"actor,omitempty"`
	Text      string `json:"text"`
}
type NoteResult struct {
	StartResult
	TaskID     *int64 `json:"task_id,omitempty"`
	EventID    int64  `json:"event_id"`
	RecordedAt string `json:"recorded_at"`
}
type NoteWriter func(context.Context, NoteParams, time.Time, json.RawMessage) (json.RawMessage, error)

func AddComment(ctx context.Context, endpoint, credential string, params NoteParams) (NoteResult, error) {
	return callNote(ctx, endpoint, credential, "comment.add", params)
}

func callNote(ctx context.Context, endpoint, credential, method string, params NoteParams) (NoteResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if params.Reason != "" && (method != "decision.add" || ValidateReason(params.Reason) != nil) {
		return NoteResult{}, ErrProtocol
	}
	if err != nil || params.TaskID != nil && *params.TaskID <= 0 || params.Actor != "" && !ValidActor(params.Actor) || ValidateReason(params.Text) != nil {
		return NoteResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return NoteResult{}, err
	}
	var result NoteResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || !sameTask(params.TaskID, result.TaskID) || result.EventID <= 0 {
		return NoteResult{}, ErrProtocol
	}
	if _, ok := parseStamp(result.RecordedAt); !ok {
		return NoteResult{}, ErrProtocol
	}
	return result, nil
}

func commentAdd(ctx context.Context, fields map[string]json.RawMessage, write NoteWriter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	return addNote(ctx, fields, write, started, id, false)
}

func addNote(ctx context.Context, fields map[string]json.RawMessage, write NoteWriter, started time.Time, id json.RawMessage, decision bool) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	session := querySessionID(fields)
	actor := taskActor(fields)
	task := queryTaskID(fields)
	if session == "" || actor == nil || fields["task_id"] != nil && task == nil {
		return nil, invalid
	}
	params := NoteParams{SessionID: session, TaskID: task, Actor: *actor}
	if jsonv2.Unmarshal(fields["text"], &params.Text) != nil || ValidateReason(params.Text) != nil {
		return nil, invalid
	}
	for key := range fields {
		switch key {
		case "session_id", "actor", "task_id", "text":
		case "reason":
			if !decision || jsonv2.Unmarshal(fields["reason"], &params.Reason) != nil || ValidateReason(params.Reason) != nil {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, params, started, id))
}
