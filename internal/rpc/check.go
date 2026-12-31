package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"regexp"
	"strings"
	"time"
	"uuid"
)

var ErrUnknownCriterion = errors.New("unknown criterion_id. Check the current task criteria with wip task-show")
var ErrNoCheck = errors.New("no current check result to invalidate")

type CheckSummary struct {
	CriterionID int64  `json:"criterion_id,omitempty"`
	Name        string `json:"name"`
	Outcome     string `json:"outcome"`
	Reporter    string `json:"reporter"`
	FinishedAt  string `json:"finished_at"`
}

type CheckReport struct {
	TestingStepID int64 `json:"testing_step_id,omitempty"`
	CheckSummary
	Revision       int64     `json:"revision"`
	StartedAt      string    `json:"started_at"`
	SourceRevision *string   `json:"source_revision,omitempty"`
	SourceDigest   *string   `json:"source_digest,omitempty"`
	Command        *string   `json:"command,omitempty"`
	Notes          *string   `json:"notes,omitempty"`
	Evidence       *[]string `json:"evidence,omitempty"`
}

type CheckParams struct {
	SessionID    string      `json:"session_id"`
	TaskID       *int64      `json:"task_id,omitempty"`
	IfVersion    *int64      `json:"if_version,omitempty"`
	Report       CheckReport `json:"report"`
	InvocationID int64       `json:"-"`
}

type CheckResult struct {
	StartResult
	Revision int64  `json:"revision"`
	EventID  int64  `json:"event_id"`
	TaskID   *int64 `json:"task_id,omitempty"`
	Version  *int64 `json:"version,omitempty"`
	StepID   *int64 `json:"step_id,omitempty"`
	CheckSummary
}

type CheckWriter func(context.Context, CheckParams, time.Time, json.RawMessage) (json.RawMessage, error)

func ParseCheck(raw []byte) (CheckReport, error) {
	var report CheckReport
	if jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil || report.Revision <= 0 {
		return CheckReport{}, ErrProtocol
	}
	return validateCheck(raw, report)
}

func validateCheck(raw []byte, report CheckReport) (CheckReport, error) {
	if !report.CheckSummary.valid() {
		return CheckReport{}, ErrProtocol
	}
	fields := object(raw)
	if fields["testing_step_id"] != nil && report.TestingStepID <= 0 || fields["criterion_id"] != nil && report.CriterionID <= 0 {
		return CheckReport{}, ErrProtocol
	}
	for _, value := range fields {
		if string(value) == "null" {
			return CheckReport{}, ErrProtocol
		}
	}
	for _, value := range []*string{report.SourceRevision, report.SourceDigest, report.Command, report.Notes} {
		if value != nil && !safePlanText(*value) {
			return CheckReport{}, ErrProtocol
		}
	}
	if report.Evidence != nil {
		var items []json.RawMessage
		if json.Unmarshal(fields["evidence"], &items) != nil {
			return CheckReport{}, ErrProtocol
		}
		for i, item := range items {
			if string(item) == "null" || !safePlanText((*report.Evidence)[i]) {
				return CheckReport{}, ErrProtocol
			}
		}
	}
	start, ok := checkTime(report.StartedAt)
	finish, valid := checkTime(report.FinishedAt)
	if !ok || !valid || finish.Before(start) {
		return CheckReport{}, ErrProtocol
	}
	report.StartedAt = start.Format(time.RFC3339Nano)
	report.FinishedAt = finish.Format(time.RFC3339Nano)
	return report, nil
}

var checkTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,6})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func checkTime(value string) (time.Time, bool) {
	if !checkTimestamp.MatchString(value) {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	at = at.UTC()
	return at, err == nil && at.Year() >= 0 && at.Year() <= 9999
}

func (s CheckSummary) valid() bool {
	if s.CriterionID < 0 || !ValidActor(s.Reporter) || strings.TrimSpace(s.Name) == "" || !safePlanText(s.Name) {
		return false
	}
	switch s.Outcome {
	case "passed", "failed", "invalidated":
		return true
	}
	return false
}

func validSummaries(raw json.RawMessage, reports []CheckSummary, criteria []Rule) bool {
	var fields []map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(reports) {
		return false
	}
	ids := make(map[int64]bool, len(criteria))
	for _, criterion := range criteria {
		ids[criterion.ID] = true
	}
	for i, report := range reports {
		if fields[i]["criterion_id"] != nil && !ids[report.CriterionID] {
			return false
		}
		if !report.valid() {
			return false
		}
		if _, ok := parseStamp(report.FinishedAt); !ok {
			return false
		}
	}
	return true
}

func sendCheck(ctx context.Context, endpoint, credential, method string, params CheckParams) (CheckResult, error) {
	id, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID != nil && *params.TaskID <= 0 || params.IfVersion != nil && *params.IfVersion <= 0 {
		return CheckResult{}, ErrProtocol
	}
	encoded, err := json.Marshal(params.Report)
	if err != nil {
		return CheckResult{}, err
	}
	report, err := ParseCheck(encoded)
	if err != nil {
		return CheckResult{}, err
	}
	params.Report = report
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return CheckResult{}, err
	}
	var result CheckResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != id.String() || !validProjectID(result.ProjectID) || result.Revision != report.Revision || result.EventID <= 0 || result.CheckSummary != report.CheckSummary || !sameTask(result.TaskID, params.TaskID) {
		return CheckResult{}, ErrProtocol
	}
	fields := object(raw)
	if fields["criterion_id"] != nil && result.CriterionID <= 0 {
		return CheckResult{}, ErrProtocol
	}
	if result.TaskID == nil {
		if fields["task_id"] != nil || fields["version"] != nil {
			return CheckResult{}, ErrProtocol
		}
	} else if result.Version == nil || *result.Version != result.EventID || params.IfVersion != nil && *result.Version <= *params.IfVersion {
		return CheckResult{}, ErrProtocol
	}
	if report.Outcome == "invalidated" {
		if fields["step_id"] != nil {
			return CheckResult{}, ErrProtocol
		}
	} else if result.StepID == nil || *result.StepID <= 0 {
		return CheckResult{}, ErrProtocol
	}
	return result, nil
}
