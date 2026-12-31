package rpc

import (
	"encoding/json"
	"fmt"
	"strings"
)

type TestingRound struct {
	Round    int64 `json:"round"`
	ReviewID int64 `json:"review_id"`
	Source
	Attempt    *ReviewAttempt `json:"attempt,omitempty"`
	Superseded bool           `json:"superseded,omitempty"`
}

func (t TestingRound) Summary() string {
	return fmt.Sprintf("Final testing #%d", t.Round)
}

func (t TestingRound) valid(status, summary string) bool {
	if t.Round < 2 || t.ReviewID <= 0 || strings.TrimSpace(t.Source.Revision) == "" || strings.TrimSpace(t.Source.Digest) == "" || summary != t.Summary() || t.Superseded && status != "closed" {
		return false
	}
	if t.Attempt == nil {
		return status == "open" || t.Superseded
	}
	// A later invalidation reopens the round without changing its last outcome.
	if status == "open" && t.Attempt.Outcome == "succeeded" {
		return t.Attempt.valid("closed", true)
	}
	return t.Attempt.valid(status, true) && (status == "open" || status == "active" || status == "closed" && (t.Superseded || t.Attempt.Outcome == "succeeded"))
}

func validTestingTask(fields map[string]json.RawMessage, task *TaskSummary, action string, completed, total int) bool {
	if fields["testing_task"] == nil {
		return task == nil
	}
	delete(fields, "testing_task")
	if task == nil || task.Testing == nil || !task.valid() || completed >= total || task.Status == "closed" {
		return false
	}
	switch action {
	case "step-start":
		return task.Status == "open"
	case "step-finish", "verify":
		return task.Status == "active"
	case "session-resume", "blocked", "draft-decision", "answer", "revise":
		return true
	}
	return false
}
