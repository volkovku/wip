package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type SessionSummary struct {
	StartResult
	State string `json:"state"`
	Issue string `json:"issue"`
}

func ListSessions(ctx context.Context, endpoint, credential, project string) ([]SessionSummary, error) {
	raw, err := call(ctx, endpoint, credential, "session.list", struct {
		ProjectID string `json:"project_id,omitempty"`
	}{project})
	if err != nil {
		return nil, err
	}
	var sessions []SessionSummary
	if jsonv2.Unmarshal(raw, &sessions, jsonv2.RejectUnknownMembers(true)) != nil || sessions == nil {
		return nil, ErrProtocol
	}
	for _, s := range sessions {
		id, err := uuid.Parse(s.SessionID)
		if err != nil || id.String() != s.SessionID || !validProjectID(s.ProjectID) || project != "" && s.ProjectID != project || s.Issue == "" || (s.State != "open" && s.State != "paused" && s.State != "finished") {
			return nil, ErrProtocol
		}
	}
	return sessions, nil
}

func sessionList(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	var project string
	if fields == nil || len(fields) > 1 || len(fields) == 1 && (!nonblank(fields["project_id"], &project) || !validProjectID(project)) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Sessions == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(methods.Sessions(ctx, project))
}
