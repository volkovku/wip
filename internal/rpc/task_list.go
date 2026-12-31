package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"time"
	"uuid"
)

type TaskList struct {
	QueryIdentity
	Tasks []TaskSummary `json:"tasks"`
}
type Delivery struct {
	ReviewID    int64  `json:"review_id"`
	Destination string `json:"destination"`
	StepID      int64  `json:"step_id,omitempty"`
	Actor       string `json:"actor,omitempty"`
	StartedAt   string `json:"started_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	Outcome     string `json:"outcome,omitempty"`
	ElapsedUS   int64  `json:"elapsed_us"`
}

type ReviewAttempt struct {
	StepID     int64  `json:"step_id"`
	Actor      string `json:"actor"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
}

type WorkTime struct {
	ElapsedUS    int64  `json:"elapsed_us"`
	RunningSince string `json:"running_since,omitempty"`
}

// WorkTime is stable for the same history. A live clock starts at the last
// transition into uninterrupted work and extends the recorded total.
func (w WorkTime) Elapsed(now time.Time) int64 {
	if w.RunningSince == "" {
		return w.ElapsedUS
	}
	since, ok := parseStamp(w.RunningSince)
	if !ok {
		return w.ElapsedUS
	}
	return w.ElapsedUS + max(0, now.UnixMicro()-since.UnixMicro())
}

func FormatWork(elapsedUS int64) string {
	seconds := elapsedUS / 1e6
	switch {
	case seconds >= 3600:
		return fmt.Sprintf("%dh %02dm %02ds", seconds/3600, seconds/60%60, seconds%60)
	case seconds >= 60:
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

func (w *WorkTime) valid() bool {
	if w == nil {
		return true
	}
	_, ok := parseStamp(w.RunningSince)
	return w.ElapsedUS >= 0 && (w.RunningSince == "" || ok)
}

type TaskSummary struct {
	Testing          *TestingRound  `json:"testing,omitempty"`
	Work             *WorkTime      `json:"work,omitempty"`
	ReviewAttempt    *ReviewAttempt `json:"review_attempt,omitempty"`
	Delivery         *Delivery      `json:"delivery,omitempty"`
	ReviewSuperseded bool           `json:"review_superseded,omitempty"`
	ReviewTask       bool           `json:"review_task,omitempty"`
	ReviewID         int64          `json:"review_id,omitempty"`
	Finding          int64          `json:"finding,omitempty"`
	ReviewTarget     int64          `json:"review_target,omitempty"`
	TaskID           int64          `json:"task_id"`
	Status           string         `json:"status"`
	Summary          string         `json:"summary"`
}

func GetTaskList(ctx context.Context, endpoint, credential, selector string) (TaskList, error) {
	id, err := uuid.Parse(selector)
	if err != nil {
		return TaskList{}, err
	}
	raw, err := call(ctx, endpoint, credential, "task.list", struct {
		SessionID string `json:"session_id"`
	}{selector})
	if err != nil {
		return TaskList{}, err
	}
	var result TaskList
	if len(object(raw)) != 5 || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(id.String()) || result.Revision == nil || result.Tasks == nil {
		return TaskList{}, ErrProtocol
	}
	for _, task := range result.Tasks {
		if !task.valid() {
			return TaskList{}, ErrProtocol
		}
	}
	return result, nil
}
func taskList(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.TaskList == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := methods.TaskList(ctx, id)
	return timedResult(ctx, result, err)
}
func (a ReviewAttempt) valid(status string, correction bool) bool {
	if a.StepID <= 0 || !ValidReviewActor(a.Actor) || (a.Actor == "tdd") != correction {
		return false
	}
	start, ok := parseStamp(a.StartedAt)
	if !ok {
		return false
	}
	if status == "active" {
		return a.Outcome == "" && a.FinishedAt == ""
	}
	end, ok := parseStamp(a.FinishedAt)
	return ok && !end.Before(start) && ValidOutcome(a.Outcome) && (a.Outcome != "succeeded" || status == "closed")
}

func (task TaskSummary) valid() bool {
	if task.TaskID <= 0 || task.Summary == "" || !task.Work.valid() || task.Work != nil && task.Work.RunningSince != "" && (task.Status == "closed" || task.Status == "blocked") {
		return false
	}
	if task.Testing != nil {
		return !task.ReviewTask && task.Delivery == nil && task.ReviewAttempt == nil && task.ReviewID == 0 && task.Finding == 0 && task.ReviewTarget == 0 && !task.ReviewSuperseded && task.Testing.valid(task.Status, task.Summary)
	}
	if d := task.Delivery; d != nil {
		if task.ReviewTask || task.ReviewID != 0 || task.Finding != 0 || task.ReviewTarget != 0 || task.ReviewSuperseded || d.ReviewID <= 0 || !ValidActor(d.Destination) || d.ElapsedUS < 0 {
			return false
		}
		if d.StepID == 0 {
			return (task.Status == "open" || task.Status == "blocked") && d.Actor == "" && d.StartedAt == "" && d.FinishedAt == "" && d.Outcome == "" && d.ElapsedUS == 0
		}
		if d.StepID < 0 || !ValidActor(d.Actor) {
			return false
		}
		if _, ok := parseStamp(d.StartedAt); !ok {
			return false
		}
		if task.Status == "active" {
			return d.Outcome == "" && d.FinishedAt == ""
		}
		_, ok := parseStamp(d.FinishedAt)
		return ok && ValidOutcome(d.Outcome) && (task.Status == "closed" && d.Outcome == "succeeded" || task.Status == "open" && d.Outcome != "succeeded")
	}
	if task.ReviewAttempt != nil && !task.ReviewTask {
		return false
	}
	if task.ReviewTask {
		if task.Status == "active" && task.ReviewAttempt == nil || task.ReviewAttempt != nil && !task.ReviewAttempt.valid(task.Status, task.Finding != 0) {
			return false
		}
		if task.ReviewID < 0 || task.Finding < 0 || task.ReviewTarget < 0 || task.ReviewTarget == task.TaskID || task.Status != "open" && task.Status != "closed" && task.Status != "active" {
			return false
		}
		if task.ReviewSuperseded {
			return task.Status == "closed" && task.ReviewTarget > 0 && task.Finding == 0 && task.ReviewID == 0
		}
		return (task.Finding > 0 || task.Status == "closed") == (task.ReviewID > 0)
	}
	if task.ReviewID != 0 || task.Finding != 0 || task.ReviewTarget != 0 || task.ReviewSuperseded {
		return false
	}
	return task.Status == "open" || task.Status == "closed" || task.Status == "active" || task.Status == "blocked"
}

func (task TaskSummary) validClaim(claim *Claim) bool {
	if task.ReviewTask || task.Testing != nil {
		return claim == nil
	}
	return task.Status != "active" && task.Status != "open" || (task.Status == "active") == (claim != nil)
}
