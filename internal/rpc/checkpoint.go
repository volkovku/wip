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

var (
	ErrCheckpointNotFound     = errors.New("no checkpoint recorded")
	ErrStaleCheckpoint        = errors.New("stale checkpoint. Read checkpoint-show before updating")
	ErrInvalidCheckpointPatch = errors.New("invalid checkpoint patch")
	ErrSourceConflict         = errors.New("source revision conflicts with the checkpoint base")
)

type CheckpointReport struct {
	Reporter         string            `json:"reporter"`
	Revision         int64             `json:"revision"`
	IfEventID        int64             `json:"if_event_id"`
	BaseCommit       string            `json:"base_commit"`
	InitialSnapshot  string            `json:"initial_snapshot"`
	VerifiedSnapshot string            `json:"verified_snapshot,omitempty"`
	VerifiedDigest   string            `json:"verified_digest,omitempty"`
	TaskID           int64             `json:"task_id,omitempty"`
	TaskSnapshot     string            `json:"task_snapshot,omitempty"`
	CheckRefs        []string          `json:"check_refs"`
	Environment      map[string]string `json:"environment"`
	NextAction       string            `json:"next_action,omitempty"`
	Blocker          string            `json:"blocker,omitempty"`
}
type CheckpointParams struct {
	SessionID string            `json:"session_id"`
	Report    *CheckpointReport `json:"report"`
}
type CheckpointResult struct {
	StartResult
	EventID          int64             `json:"event_id"`
	Report           *CheckpointReport `json:"report"`
	ReviewSuperseded bool              `json:"review_superseded,omitempty"`
	LatestReview     *ReviewReport     `json:"latest_review,omitempty"`
}
type CheckpointReader func(context.Context, string) (CheckpointResult, error)
type CheckpointWriter func(context.Context, CheckpointParams, time.Time, json.RawMessage) (json.RawMessage, error)

func ParseCheckpoint(raw []byte) (*CheckpointReport, error) {
	if len(raw) > 1<<20 {
		return nil, ErrProtocol
	}
	return DecodeCheckpointReport(raw)
}

// DecodeCheckpointReport validates a stored report or reply. JSON escaping can
// expand the original submission beyond the input limit.
func DecodeCheckpointReport(raw []byte) (*CheckpointReport, error) {
	var report CheckpointReport
	fields := object(raw)
	if !requiredValues(fields, "if_event_id", "base_commit", "initial_snapshot") || jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil || !ValidActor(report.Reporter) || report.Revision <= 0 || report.IfEventID < 0 || report.CheckRefs == nil || report.Environment == nil {
		return nil, ErrProtocol
	}
	for _, value := range fields {
		if string(value) == "null" {
			return nil, ErrProtocol
		}
	}
	if (report.TaskID > 0) != (report.TaskSnapshot != "") || report.TaskID < 0 || fields["task_id"] != nil && report.TaskID == 0 || (report.VerifiedSnapshot != "") != (report.VerifiedDigest != "") || report.NextAction == "" && report.Blocker == "" {
		return nil, ErrProtocol
	}
	for key, value := range map[string]string{"base_commit": report.BaseCommit, "initial_snapshot": report.InitialSnapshot, "verified_snapshot": report.VerifiedSnapshot, "verified_digest": report.VerifiedDigest, "task_snapshot": report.TaskSnapshot, "next_action": report.NextAction, "blocker": report.Blocker} {
		if fields[key] != nil && !checkpointText(value) {
			return nil, ErrProtocol
		}
	}
	for _, ref := range report.CheckRefs {
		if !checkpointText(ref) {
			return nil, ErrProtocol
		}
	}
	for key, value := range report.Environment {
		switch key {
		case "TERM", "COLORTERM", "COLUMNS", "LINES", "TMPDIR", "GOTMPDIR", "GOCACHE", "GOMODCACHE", "CGO_ENABLED", "GOOS", "GOARCH", "GOTOOLCHAIN", "GOPATH", "GOROOT", "GOMAXPROCS", "LANG", "LC_ALL", "TZ":
		default:
			return nil, ErrProtocol
		}
		if !checkpointText(value) {
			return nil, ErrProtocol
		}
	}
	return &report, nil
}

func checkpointText(value string) bool { return strings.TrimSpace(value) != "" && safePlanText(value) }

func decodeCheckpoint(raw []byte, session string) (CheckpointResult, error) {
	var result CheckpointResult
	id, err := uuid.Parse(session)
	if err != nil || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != id.String() || !validProjectID(result.ProjectID) || result.EventID <= 0 {
		return CheckpointResult{}, ErrProtocol
	}
	fields := object(raw)
	report, err := DecodeCheckpointReport(fields["report"])
	if err != nil || result.EventID <= report.IfEventID {
		return CheckpointResult{}, ErrProtocol
	}
	if fields["latest_review"] != nil {
		if _, err := ParseReview(fields["latest_review"]); err != nil {
			return CheckpointResult{}, ErrProtocol
		}
	}
	return result, nil
}
