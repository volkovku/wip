package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"
	"uuid"
)

type SessionChange struct {
	SessionID    string `json:"session_id"`
	Actor        string `json:"actor,omitempty"`
	Reason       string `json:"reason,omitempty"`
	InvocationID int64  `json:"-"`
}

type SessionUpdate struct {
	StartResult
	State      string `json:"state"`
	EventID    int64  `json:"event_id"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type SessionWriter func(context.Context, SessionChange, time.Time, json.RawMessage) (json.RawMessage, error)

var ErrSessionPending = errors.New("session pending")
var ErrSessionPaused = errors.New("session paused. Run wip session-resume")
var ErrSessionNotPaused = errors.New("session not paused")

func changeSession(ctx context.Context, endpoint, credential, method, state string, params SessionChange) (SessionUpdate, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.Actor != "" && !ValidActor(params.Actor) || params.Reason != "" && (method != "session.pause" || ValidateReason(params.Reason) != nil) {
		return SessionUpdate{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return SessionUpdate{}, err
	}
	var result SessionUpdate
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.State != state || result.EventID <= 0 || state != "finished" && result.FinishedAt != "" {
		return SessionUpdate{}, ErrProtocol
	}
	if state == "finished" {
		if _, ok := parseStamp(result.FinishedAt); !ok {
			return SessionUpdate{}, ErrProtocol
		}
	}
	return result, nil
}

func sessionChange(ctx context.Context, fields map[string]json.RawMessage, write SessionWriter, started time.Time, id json.RawMessage, invocation int64, reason string) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	actor := taskActor(fields)
	if session == "" || actor == nil || len(fields) != 1 && (len(fields) != 2 || fields["actor"] == nil) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, SessionChange{SessionID: session, Actor: *actor, Reason: reason, InvocationID: invocation}, started, id))
}
