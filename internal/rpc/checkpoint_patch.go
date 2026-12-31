package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
	"uuid"
)

type CheckpointPatch struct {
	Reporter         string          `json:"reporter"`
	Revision         int64           `json:"revision"`
	IfEventID        int64           `json:"if_event_id"`
	VerifiedSnapshot json.RawMessage `json:"verified_snapshot,omitempty"`
	VerifiedDigest   json.RawMessage `json:"verified_digest,omitempty"`
	TaskID           json.RawMessage `json:"task_id,omitempty"`
	TaskSnapshot     json.RawMessage `json:"task_snapshot,omitempty"`
	NextAction       json.RawMessage `json:"next_action,omitempty"`
	Blocker          json.RawMessage `json:"blocker,omitempty"`
	Environment      json.RawMessage `json:"environment,omitempty"`
	AppendCheckRefs  json.RawMessage `json:"append_check_refs,omitempty"`
}

type CheckpointPatchParams struct {
	SessionID string           `json:"session_id"`
	Report    *CheckpointPatch `json:"report"`
}

type CheckpointConfirmation struct {
	StartResult
	Revision int64 `json:"revision"`
	EventID  int64 `json:"event_id"`
}

type CheckpointPatcher func(context.Context, CheckpointPatchParams, time.Time, json.RawMessage) (json.RawMessage, error)

func ParseCheckpointPatch(raw []byte) (*CheckpointPatch, error) {
	var p CheckpointPatch
	if len(raw) > 1<<20 || jsonv2.Unmarshal(raw, &p, jsonv2.RejectUnknownMembers(true)) != nil || !ValidActor(p.Reporter) || p.Revision <= 0 || p.IfEventID <= 0 {
		return nil, ErrProtocol
	}
	if p.VerifiedSnapshot == nil && p.TaskID == nil && p.NextAction == nil && p.Blocker == nil && p.Environment == nil && p.AppendCheckRefs == nil {
		return nil, ErrProtocol
	}
	if (p.VerifiedSnapshot == nil) != (p.VerifiedDigest == nil) || (p.TaskID == nil) != (p.TaskSnapshot == nil) || (string(p.TaskID) == "null") != (string(p.TaskSnapshot) == "null") {
		return nil, ErrProtocol
	}
	for _, raw := range []json.RawMessage{p.VerifiedSnapshot, p.VerifiedDigest, p.Environment, p.AppendCheckRefs} {
		if string(raw) == "null" {
			return nil, ErrProtocol
		}
	}
	if p.TaskID != nil && string(p.TaskID) != "null" {
		var id int64
		if json.Unmarshal(p.TaskID, &id) != nil || id <= 0 {
			return nil, ErrProtocol
		}
	}
	for _, raw := range []json.RawMessage{p.VerifiedSnapshot, p.VerifiedDigest, p.TaskSnapshot, p.NextAction, p.Blocker} {
		if raw == nil || string(raw) == "null" {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) != nil || !checkpointText(value) {
			return nil, ErrProtocol
		}
	}
	return &p, nil
}

func PatchCheckpoint(ctx context.Context, endpoint, credential string, params CheckpointPatchParams) (CheckpointConfirmation, error) {
	raw, err := call(ctx, endpoint, credential, "checkpoint.patch", params)
	if err != nil {
		return CheckpointConfirmation{}, err
	}
	var result CheckpointConfirmation
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.Report == nil || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.Revision != params.Report.Revision || result.EventID <= params.Report.IfEventID {
		return CheckpointConfirmation{}, ErrProtocol
	}
	return result, nil
}

func checkpointPatch(ctx context.Context, fields map[string]json.RawMessage, write CheckpointPatcher, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	patch, err := ParseCheckpointPatch(fields["report"])
	if session == "" || len(fields) != 2 || err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid checkpoint patch"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, CheckpointPatchParams{SessionID: session, Report: patch}, started, id))
}
