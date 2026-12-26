package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

type SessionMethods struct {
	Start  SessionStarter
	Status func(context.Context, string) (SessionStatus, error)
}

var ErrSessionNotFound = errors.New("session not found")

type SessionStatus struct {
	SessionID   string  `json:"session_id"`
	ProjectID   string  `json:"project_id"`
	Goal        string  `json:"goal"`
	State       string  `json:"state"`
	Branch      string  `json:"branch"`
	WorkingTree string  `json:"working_tree"`
	StartedAt   string  `json:"started_at"`
	FinishedAt  *string `json:"finished_at"`
	Issue       Issue   `json:"issue"`
}

func GetSessionStatus(ctx context.Context, endpoint, credential, selector string) (SessionStatus, error) {
	id, err := uuid.Parse(selector)
	if err != nil {
		return SessionStatus{}, err
	}
	raw, err := call(ctx, endpoint, credential, "session.status", struct {
		SessionID string `json:"session_id"`
	}{selector})
	if err != nil {
		return SessionStatus{}, err
	}
	fields := object(raw)
	var status SessionStatus
	if len(fields) != 9 || fields["finished_at"] == nil || jsonv2.Unmarshal(raw, &status, jsonv2.RejectUnknownMembers(true)) != nil ||
		status.SessionID != id.String() || !validProjectID(status.ProjectID) ||
		strings.TrimSpace(status.Branch) == "" || strings.TrimSpace(status.WorkingTree) == "" ||
		status.Issue.validate() != nil || status.Goal != Goal(status.Issue.Value) || !validTimes(status) {
		return SessionStatus{}, ErrProtocol
	}
	return status, nil
}

func validIssueKind(kind string) bool {
	return kind == "prompt" || kind == "file" || kind == "url"
}

func validTimes(status SessionStatus) bool {
	started, err := time.Parse(time.RFC3339Nano, status.StartedAt)
	if err != nil || started.UTC().Format(time.RFC3339Nano) != status.StartedAt {
		return false
	}
	if status.FinishedAt == nil {
		return status.State == "open"
	}
	finished, err := time.Parse(time.RFC3339Nano, *status.FinishedAt)
	return err == nil && status.State == "finished" && !finished.Before(started) && finished.UTC().Format(time.RFC3339Nano) == *status.FinishedAt
}

func sessionStatus(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	var selector string
	if len(fields) != 1 || !nonblank(fields["session_id"], &selector) {
		return nil, &Error{-32602, "Invalid params"}
	}
	id, err := uuid.Parse(selector)
	if err != nil {
		return nil, &Error{-32602, "Invalid params"}
	}
	if methods.Status == nil {
		return nil, &Error{-32601, "Method not found"}
	}
	status, err := methods.Status(ctx, id.String())
	if errors.Is(err, ErrSessionNotFound) {
		return nil, &Error{-32001, "session not found"}
	}
	if err != nil {
		return nil, &Error{-32603, "Could not read session"}
	}
	data, err := json.Marshal(status)
	if err != nil {
		return nil, &Error{-32603, "Could not encode session"}
	}
	return data, nil
}

func Goal(issue string) string {
	for line := range strings.SplitSeq(issue, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 120 {
			return string([]rune(line)[:120]) + "…"
		}
		return line
	}
	return ""
}

// Check the escaped result with the longest microsecond timestamp and a UUID request ID before committing.
func statusFits(params StartParams) bool {
	id := uuid.UUID{}.String()
	status := SessionStatus{
		SessionID: id, ProjectID: params.ProjectID, Goal: Goal(params.Issue.Value), State: "open",
		Branch: params.Branch, WorkingTree: params.WorkingTree, StartedAt: "2000-01-01T00:00:00.123456Z", Issue: params.Issue,
	}
	result, err := json.Marshal(status)
	if err != nil {
		return false
	}
	return resultFits(json.RawMessage(`"`+id+`"`), result)
}
