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
	// Committed reports the session ID after a successful workflow write.
	Committed   func(string)
	History     HistoryReader
	TaskShow    func(context.Context, string, int64) (TaskDetail, error)
	TaskList    func(context.Context, string) (TaskList, error)
	Next        func(context.Context, string) (SessionNext, error)
	TrackQuery  QueryTracker
	StartTask   TaskStarter
	BlockTask   TaskWriter
	HandoffTask TaskWriter
	UnblockTask TaskWriter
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

type Workflow struct {
	Revision      *int64            `json:"revision"`
	Approval      *string           `json:"approval"`
	Stage         string            `json:"stage"`
	Completed     int               `json:"completed"`
	Total         int               `json:"total"`
	Blocked       int               `json:"blocked"`
	Reason        string            `json:"reason"`
	LatestReports []json.RawMessage `json:"latest_reports"`
}

type SessionStatus struct {
	LastActivityAt string   `json:"last_activity_at"`
	SessionID      string   `json:"session_id"`
	ProjectID      string   `json:"project_id"`
	Goal           string   `json:"goal"`
	State          string   `json:"state"`
	Branch         string   `json:"branch"`
	WorkingTree    string   `json:"working_tree"`
	StartedAt      string   `json:"started_at"`
	FinishedAt     *string  `json:"finished_at"`
	Issue          Issue    `json:"issue"`
	Workflow       Workflow `json:"workflow"`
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
	if len(fields) != 11 || !statusWorkflowValid(fields["workflow"]) || fields["finished_at"] == nil || jsonv2.Unmarshal(raw, &status, jsonv2.RejectUnknownMembers(true)) != nil ||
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
		return status.State == "open" && status.Workflow.Stage != "finished" && status.Workflow.Stage != "session-resume" || status.State == "paused" && status.Workflow.Stage == "session-resume"
	}
	finished, ok := parseStamp(*status.FinishedAt)
	return ok && status.State == "finished" && status.Workflow.Stage == "finished" && !finished.Before(started) && !activity.Before(finished)
}

func sessionStatus(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Status == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(methods.Status(ctx, id))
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
	return statusSizeFits(resultSize(json.RawMessage(`"`+id+`"`), result), result)
}

// Only the encoded workflow member receives this separate allowance.
const workflowAllowance = 8 << 10

func statusSizeFits(size int, result json.RawMessage) bool {
	workflow := object(result)["workflow"]
	memberSize := len(`,"workflow":`) + len(workflow)
	return workflow != nil && memberSize <= workflowAllowance && size-memberSize <= maxStatusBytes
}

func statusWorkflowValid(raw json.RawMessage) bool {
	var w Workflow
	fields := object(raw)
	if len(fields) != 8 || !requiredValues(fields, "completed", "total", "blocked") || fields["revision"] == nil || fields["approval"] == nil || jsonv2.Unmarshal(raw, &w, jsonv2.RejectUnknownMembers(true)) != nil {
		return false
	}
	if w.LatestReports == nil || len(w.LatestReports) > 0 || w.Reason == "" || w.Completed < 0 || w.Blocked < 0 || w.Completed > w.Total || w.Blocked > w.Total-w.Completed {
		return false
	}
	return validDecision(w.Revision, w.Approval, w.Stage, w.Total, w.Completed)
}
