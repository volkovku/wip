package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	jsonv2 "encoding/json/v2"
)

type SessionMethods struct {
	StartTask   TaskStarter
	RejectPlan  PlanDecider
	ApprovePlan PlanDecider
	ReadPlan    PlanReader
	ImportPlan  PlanImporter
	FinishStep  StepFinisher
	StartStep   StepStarter
	Now         func() time.Time
	Start       SessionStarter
	Status      func(context.Context, string) (SessionStatus, error)
}

var ErrSessionNotFound = errors.New("session not found")

type SessionStatus struct {
	LastActivityAt string  `json:"last_activity_at"`
	SessionID      string  `json:"session_id"`
	ProjectID      string  `json:"project_id"`
	Goal           string  `json:"goal"`
	State          string  `json:"state"`
	Branch         string  `json:"branch"`
	WorkingTree    string  `json:"working_tree"`
	StartedAt      string  `json:"started_at"`
	FinishedAt     *string `json:"finished_at"`
	Issue          Issue   `json:"issue"`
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
	if len(fields) != 10 || fields["finished_at"] == nil || jsonv2.Unmarshal(raw, &status, jsonv2.RejectUnknownMembers(true)) != nil ||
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

func parseStamp(stamp string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, stamp)
	return at, err == nil && at.Nanosecond()%1000 == 0 && at.UTC().Format(time.RFC3339Nano) == stamp
}

func validTimes(status SessionStatus) bool {
	started, ok := parseStamp(status.StartedAt)
	if !ok {
		return false
	}
	activity, ok := parseStamp(status.LastActivityAt)
	if !ok || activity.Before(started) {
		return false
	}
	if status.FinishedAt == nil {
		return status.State == "open"
	}
	finished, ok := parseStamp(*status.FinishedAt)
	return ok && status.State == "finished" && !finished.Before(started) && !activity.Before(finished)
}

func sessionStatus(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	var selector string
	if len(fields) != 1 || !nonblank(fields["session_id"], &selector) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	id, err := uuid.Parse(selector)
	if err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Status == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	status, err := methods.Status(ctx, id.String())
	if errors.Is(err, ErrSessionNotFound) {
		return nil, &Error{CodeSessionNotFound, "session not found"}
	}
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not read session"}
	}
	data, err := json.Marshal(status)
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not encode session"}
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
		Branch: params.Branch, WorkingTree: params.WorkingTree, Issue: params.Issue,
		LastActivityAt: "2000-01-01T00:00:00.123456Z", StartedAt: "2000-01-01T00:00:00.123456Z",
	}
	result, err := json.Marshal(status)
	if err != nil {
		return false
	}
	return resultSize(json.RawMessage(`"`+id+`"`), result) <= maxStatusBytes
}
