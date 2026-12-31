package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"strings"
	"time"
	"uuid"
)

type ClientRejection struct {
	SessionID     string `json:"session_id"`
	Command       string `json:"command"`
	TaskID        *int64 `json:"task_id,omitempty"`
	StepID        *int64 `json:"step_id,omitempty"`
	StartedAt     string `json:"started_at"`
	DurationMS    int64  `json:"duration_ms"`
	ErrorCode     int    `json:"error_code"`
	Retrospective bool   `json:"retrospective,omitempty"`
}

type RejectionWriter func(context.Context, ClientRejection) error

func (r ClientRejection) valid() bool {
	method := strings.Replace(r.Command, "-", ".", 1)
	if _, ok := sessionMethods[method]; !ok || strings.Contains(r.Command, ".") || r.ErrorCode != CodeInvalidParams || r.DurationMS < 0 || r.DurationMS > int64((1<<63-1)/time.Millisecond) {
		return false
	}
	if _, ok := parseStamp(r.StartedAt); !ok {
		return false
	}
	if r.Retrospective && method != "session.history" && method != "session.stats" || !r.Retrospective && method == "session.stats" {
		return false
	}
	if r.TaskID != nil && (*r.TaskID <= 0 || !strings.HasPrefix(method, "check.") && !strings.HasPrefix(method, "dependency.") && method != "example.add" && method != "example.list" && method != "criterion.map" && method != "criterion.add" && method != "criterion.list" && method != "requirement.add" && method != "requirement.list" && !strings.HasPrefix(method, "task.") && method != "session.history" && method != "step.start" && method != "comment.add" && method != "decision.add") {
		return false
	}
	return r.StepID == nil || *r.StepID > 0 && method == "step.finish"
}

func invocationReport(ctx context.Context, fields map[string]json.RawMessage, write RejectionWriter) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	if !requiredValues(fields, "session_id", "command", "started_at", "duration_ms", "error_code") {
		return nil, invalid
	}
	for _, raw := range fields {
		if string(raw) == "null" {
			return nil, invalid
		}
	}
	data, err := json.Marshal(fields)
	var report ClientRejection
	if err != nil || jsonv2.Unmarshal(data, &report, jsonv2.RejectUnknownMembers(true)) != nil || !report.valid() {
		return nil, invalid
	}
	report.SessionID = querySessionID(fields)
	if report.SessionID == "" {
		return nil, invalid
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	if err := write(ctx, report); errors.Is(err, ErrSessionNotFound) {
		return nil, &Error{CodeSessionNotFound, "Session not found"}
	} else if err != nil {
		return nil, &Error{CodeInternalError, "Could not record rejection"}
	}
	return json.RawMessage("true"), nil
}

func ReportRejection(ctx context.Context, endpoint, credential string, report ClientRejection) error {
	if _, err := uuid.Parse(report.SessionID); err != nil || !report.valid() {
		return ErrProtocol
	}
	result, err := call(ctx, endpoint, credential, "invocation.report", report)
	if err != nil {
		return err
	}
	if string(result) != "true" {
		return ErrProtocol
	}
	return nil
}
