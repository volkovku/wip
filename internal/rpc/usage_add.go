package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"regexp"
	"time"
	"uuid"
)

const MaxUsageBytes = 4096

var (
	ErrUsageConflict = errors.New("usage sample conflicts with an existing report")
	ErrUsageLimit    = errors.New("session usage limit reached")
)

type UsageReport struct {
	Actor      string `json:"actor"`
	WorkerID   string `json:"worker_id"`
	SampleID   string `json:"sample_id"`
	Revision   int64  `json:"revision"`
	ObservedAt string `json:"observed_at"`
	TaskID     *int64 `json:"task_id,omitempty"`
	StepID     *int64 `json:"step_id,omitempty"`
	Stage      string `json:"stage,omitempty"`
	Input      *int64 `json:"input_tokens,omitempty"`
	Cached     *int64 `json:"cached_input_tokens,omitempty"`
	Output     *int64 `json:"output_tokens,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type UsageParams struct {
	SessionID string      `json:"session_id"`
	Report    UsageReport `json:"report"`
}

type UsageReceipt struct {
	StartResult
	Revision int64 `json:"revision"`
	Replayed bool  `json:"replayed"`
}

type UsageWriter func(context.Context, UsageParams, time.Time, json.RawMessage) (json.RawMessage, error)

var usageLabel = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func ParseUsage(raw []byte) (UsageReport, error) {
	var report UsageReport
	if len(raw) > MaxUsageBytes || jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil {
		return UsageReport{}, ErrProtocol
	}
	fields := object(raw)
	for _, value := range fields {
		if string(value) == "null" {
			return UsageReport{}, ErrProtocol
		}
	}
	if !usageLabel.MatchString(report.Actor) || !usageLabel.MatchString(report.WorkerID) || !usageLabel.MatchString(report.SampleID) ||
		report.Revision <= 0 || report.TaskID != nil && *report.TaskID <= 0 || report.StepID != nil && *report.StepID <= 0 {
		return UsageReport{}, ErrProtocol
	}
	at, ok := checkTime(report.ObservedAt)
	if !ok {
		return UsageReport{}, ErrProtocol
	}
	report.ObservedAt = at.Format(time.RFC3339Nano)
	if fields["stage"] == nil {
		report.Stage = "unclassified"
	}
	switch report.Stage {
	case "implementation", "focused_checks", "full_verification", "independent_review", "corrections", "transfer", "destination_testing", "unclassified":
	default:
		return UsageReport{}, ErrProtocol
	}
	if fields["reason"] != nil {
		switch report.Reason {
		case "missing_counters", "excluded_worker", "malformed_input", "ambiguous_jump", "interrupted", "unavailable", "unverified_reset", "parent_rollup", "inherited_baseline":
		default:
			return UsageReport{}, ErrProtocol
		}
		if report.Input != nil || report.Output != nil || report.Cached != nil {
			return UsageReport{}, ErrProtocol
		}
	} else if !validTokens(report.Input) || !validTokens(report.Output) || report.Cached != nil && (!validTokens(report.Cached) || *report.Cached > *report.Input) {
		return UsageReport{}, ErrProtocol
	}
	return report, nil
}

func validTokens(n *int64) bool { return n != nil && *n >= 0 && *n <= 1_000_000_000 }

func AddUsage(ctx context.Context, endpoint, credential string, params UsageParams) (UsageReceipt, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil {
		return UsageReceipt{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "usage.add", params)
	if err != nil {
		return UsageReceipt{}, err
	}
	var result UsageReceipt
	fields := object(raw)
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !requiredValues(fields, "replayed") ||
		result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.Revision != params.Report.Revision {
		return UsageReceipt{}, ErrProtocol
	}
	return result, nil
}

func usageAdd(ctx context.Context, fields map[string]json.RawMessage, write UsageWriter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	report, err := ParseUsage(fields["report"])
	if session == "" || len(fields) != 2 || err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	reply, err := write(ctx, UsageParams{SessionID: session, Report: report}, started, id)
	switch {
	case errors.Is(err, ErrUsageConflict):
		return nil, &Error{CodeUsageConflict, err.Error()}
	case errors.Is(err, ErrUsageLimit):
		return nil, &Error{CodeUsageLimit, err.Error()}
	case errors.Is(err, ErrProtocol):
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	return stepResult(reply, err)
}
