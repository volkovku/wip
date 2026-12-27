package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
)

type ProjectSummary struct {
	ProjectID string `json:"project_id"`
	Sessions  int    `json:"sessions"`
}

func ListProjects(ctx context.Context, endpoint, credential string) ([]ProjectSummary, error) {
	raw, err := call(ctx, endpoint, credential, "project.list", struct{}{})
	if err != nil {
		return nil, err
	}
	var projects []ProjectSummary
	if jsonv2.Unmarshal(raw, &projects, jsonv2.RejectUnknownMembers(true)) != nil || projects == nil {
		return nil, ErrProtocol
	}
	for _, p := range projects {
		if !validProjectID(p.ProjectID) || p.Sessions < 1 {
			return nil, ErrProtocol
		}
	}
	return projects, nil
}

func projectList(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	if fields == nil || len(fields) != 0 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Projects == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(methods.Projects(ctx))
}
