package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type CommandCall struct {
	ID            int64  `json:"invocation_id"`
	Command       string `json:"command"`
	Actor         string `json:"actor_id,omitempty"`
	Origin        string `json:"origin"`
	Outcome       string `json:"outcome"`
	ErrorCode     string `json:"error_code,omitempty"`
	TaskID        *int64 `json:"task_id,omitempty"`
	StepID        *int64 `json:"step_id,omitempty"`
	Started       string `json:"started_at"`
	Finished      string `json:"finished_at,omitempty"`
	DurationMS    *int64 `json:"duration_ms"`
	ResponseBytes *int64 `json:"response_bytes"`
	Retrospective bool   `json:"retrospective"`
	AfterFinish   bool   `json:"after_finish"`
}
type CommandTotals struct {
	Count         int            `json:"count"`
	ByCommand     map[string]int `json:"by_command"`
	ByOutcome     map[string]int `json:"by_outcome"`
	ServerMS      int64          `json:"server_ms"`
	ClientMS      int64          `json:"client_ms"`
	ResponseBytes int64          `json:"response_bytes"`
}
type CommandLog struct {
	Rows  []CommandCall `json:"rows"`
	Work  CommandTotals `json:"work"`
	Other CommandTotals `json:"other"`
}
type HistoryParams struct {
	Commands  bool   `json:"commands,omitempty"`
	Before    int64  `json:"-"`
	SessionID string `json:"session_id"`
	TaskID    *int64 `json:"task_id,omitempty"`
}
type History struct {
	StartResult
	TaskID   *int64      `json:"task_id,omitempty"`
	Commands *CommandLog `json:"commands,omitempty"`
	Events   []Event     `json:"events,omitempty"`
}

func (history History) MarshalJSON() ([]byte, error) {
	if history.Commands != nil {
		type commandHistory History
		return json.Marshal(commandHistory(history))
	}
	return json.Marshal(struct {
		StartResult
		TaskID *int64  `json:"task_id,omitempty"`
		Events []Event `json:"events"`
	}{history.StartResult, history.TaskID, history.Events})
}

type Event struct {
	Testing         *TestingRound     `json:"testing,omitempty"`
	Answers         []Answer          `json:"answers,omitempty"`
	Checkpoint      *CheckpointReport `json:"checkpoint,omitempty"`
	CorrectionBatch *CorrectionBatch  `json:"correction_batch,omitempty"`
	CorrectionCheck *CorrectionCheck  `json:"correction_check,omitempty"`
	TaskReview      *TaskReview       `json:"task_review,omitempty"`
	Text            string            `json:"text,omitempty"`
	Review          *ReviewReport     `json:"review,omitempty"`
	ID              int64             `json:"event_id"`
	InvocationID    int64             `json:"invocation_id"`
	TaskID          *int64            `json:"task_id,omitempty"`
	StepID          *int64            `json:"step_id,omitempty"`
	Revision        *int64            `json:"revision,omitempty"`
	Actor           string            `json:"actor,omitempty"`
	Reason          string            `json:"reason,omitempty"`
	Kind            string            `json:"kind"`
	Time            string            `json:"recorded_at"`
	Outcome         string            `json:"outcome,omitempty"`
	Observed        bool              `json:"finish_observed"`
	Report          *Handoff          `json:"report,omitempty"`
	CheckReport     *CheckReport      `json:"check_report,omitempty"`
}
type HistoryReader func(context.Context, HistoryParams) (History, error)

func GetHistory(ctx context.Context, endpoint, credential string, params HistoryParams) (History, error) {
	id, err := uuid.Parse(params.SessionID)
	if err != nil || params.TaskID != nil && *params.TaskID <= 0 {
		return History{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "session.history", params)
	if err != nil {
		return History{}, err
	}
	var result History
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !validProjectID(result.ProjectID) || result.SessionID != id.String() || !sameTask(params.TaskID, result.TaskID) {
		return History{}, ErrProtocol
	}
	fields := object(raw)
	if params.Commands {
		if fields["events"] != nil || result.Commands == nil || !validCommands(fields["commands"], result.Commands, result.TaskID) {
			return History{}, ErrProtocol
		}
		return result, nil
	}
	if fields["commands"] != nil || result.Events == nil || !validEvents(fields["events"], result.Events, result.TaskID) {
		return History{}, ErrProtocol
	}
	return result, nil
}
func sameTask(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func validEvents(raw json.RawMessage, events []Event, task *int64) bool {
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || len(rows) != len(events) {
		return false
	}
	var prev int64
	for i, event := range events {
		fields := object(rows[i])
		if !requiredValues(fields, "finish_observed") || event.ID <= prev || event.InvocationID <= 0 || event.Kind == "" || !ValidActor(event.Kind) || task != nil && !sameTask(task, event.TaskID) {
			return false
		}
		prev = event.ID
		if _, ok := parseStamp(event.Time); !ok {
			return false
		}
		for _, id := range []*int64{event.TaskID, event.StepID, event.Revision} {
			if id != nil && *id <= 0 {
				return false
			}
		}
		if event.Actor != "" && !ValidActor(event.Actor) || event.Reason != "" && ValidateReason(event.Reason) != nil {
			return false
		}
		if !event.validFields(fields) {
			return false
		}
	}
	return true
}

func (event Event) validFields(fields map[string]json.RawMessage) bool {
	if event.Kind != "testing-task-added" && fields["testing"] != nil {
		return false
	}
	if event.Kind != "plan-answered" && fields["answers"] != nil {
		return false
	}
	if event.Kind != "comment-added" && event.Kind != "decision-added" && fields["text"] != nil {
		return false
	}
	if event.Kind != "checkpoint-set" && fields["checkpoint"] != nil {
		return false
	}
	if event.Kind != "correction-add" && fields["correction_batch"] != nil || event.Kind != "correction-check" && fields["correction_check"] != nil {
		return false
	}
	if event.Kind != "task-review" && fields["task_review"] != nil {
		return false
	}
	if event.Kind != "session-review" && fields["review"] != nil {
		return false
	}
	if event.Kind != "step-finished" && (event.Outcome != "" || event.Observed) {
		return false
	}
	if event.Kind != "task-handoff" && fields["report"] != nil || event.Kind != "task-check" && event.Kind != "session-verify" && fields["check_report"] != nil {
		return false
	}
	if event.Kind != "task-reopened" && event.Kind != "task-blocked" && event.Kind != "plan-rejected" && event.Kind != "session-paused" && event.Kind != "decision-added" && event.Reason != "" {
		return false
	}
	switch event.Kind {
	case "plan-answered":
		return event.TaskID == nil && event.StepID == nil && event.Revision != nil && event.Actor == "dashboard" && validAnswers(event.Answers)
	case "testing-task-added":
		return event.TaskID != nil && event.Revision != nil && event.StepID == nil && event.Actor == "" && event.Testing != nil && event.Testing.Attempt == nil && event.Testing.valid("open", event.Testing.Summary())
	case "review-task-added", "delivery-task-added", "testing-task-superseded":
		return event.TaskID != nil && event.Revision != nil && event.StepID == nil && event.Actor == ""
	case "task-check", "session-verify":
		report, err := ParseCheck(fields["check_report"])
		return err == nil && (report.CriterionID == 0 || event.TaskID != nil) && (event.TaskID != nil) == (event.Kind == "task-check") && event.Revision != nil && *event.Revision == report.Revision && event.Actor == report.Reporter && event.CheckReport.StartedAt == report.StartedAt && event.CheckReport.FinishedAt == report.FinishedAt && (event.StepID == nil) == (report.Outcome == "invalidated")
	case "checkpoint-set":
		report, err := DecodeCheckpointReport(fields["checkpoint"])
		return err == nil && event.StepID == nil && event.Revision != nil && *event.Revision == report.Revision && event.Actor == report.Reporter && event.ID > report.IfEventID && (event.TaskID == nil && report.TaskID == 0 || event.TaskID != nil && *event.TaskID == report.TaskID)
	case "correction-add":
		batch, err := ParseCorrectionBatch(fields["correction_batch"])
		return err == nil && event.StepID == nil && event.Revision != nil && *event.Revision == batch.Revision && event.Actor == batch.Reporter
	case "correction-check":
		report, err := ParseCorrectionCheck(fields["correction_check"])
		return err == nil && event.StepID == nil && event.Revision != nil && *event.Revision == report.Revision && event.Actor == report.Reporter
	case "task-review":
		report, err := ParseTaskReview(fields["task_review"])
		return err == nil && event.TaskID != nil && event.StepID == nil && event.Revision != nil && *event.Revision == report.Revision && report.Reporter == event.Actor
	case "session-review":
		report, err := ParseReview(fields["review"])
		return err == nil && event.TaskID == nil && event.StepID == nil && event.Revision != nil && *event.Revision == report.Revision && event.Actor == report.Reporter
	case "session-finished":
		return event.TaskID == nil && event.StepID == nil && event.Revision != nil && event.Actor != ""
	case "session-paused", "session-resumed":
		return event.TaskID == nil && event.StepID == nil && event.Revision == nil && event.Actor != ""
	case "comment-added", "decision-added":
		return event.StepID == nil && event.Revision == nil && event.Actor != "" && ValidateReason(event.Text) == nil
	case "check-added", "check-edited", "check-deleted", "requirement-added", "requirement-edited", "requirement-deleted":
		return event.Revision != nil && event.StepID == nil && event.Actor == ""
	case "example-added", "example-edited", "example-deleted", "criterion-added", "criterion-mapped", "criterion-edited", "criterion-deleted", "dependency-removed", "dependency-added", "task-deleted", "task-moved", "task-edited", "task-added":
		return event.TaskID != nil && event.Revision != nil && event.StepID == nil && event.Actor == ""
	case "session-started":
		return event.TaskID == nil && event.StepID == nil && event.Revision == nil && event.Actor == ""
	case "plan-edited", "plan-drafted", "plan-imported", "plan-approved", "plan-rejected", "plan-discarded":
		if event.TaskID != nil || event.StepID != nil || event.Revision == nil {
			return false
		}
		if event.Kind == "plan-edited" || event.Kind == "plan-imported" || event.Kind == "plan-drafted" {
			return event.Actor == ""
		}
		return event.Actor != "" && (event.Kind != "plan-rejected" || event.Reason != "")
	case "step-started":
		// A named step may have no task, actor or revision.
		return event.StepID != nil
	case "step-finished":
		return event.StepID != nil && ValidOutcome(event.Outcome) && event.Observed == (event.Outcome == "interrupted")
	case "task-reopened", "task-completed", "task-started", "task-blocked", "task-unblocked", "task-handoff":
		if event.TaskID == nil || event.StepID != nil || event.Revision == nil || event.Actor == "" {
			return false
		}
		if event.Kind == "task-reopened" || event.Kind == "task-blocked" {
			return event.Reason != ""
		}
		if event.Kind == "task-handoff" {
			report, err := ParseHandoff(fields["report"])
			return err == nil && event.Actor == report.Reporter
		}
		return true
	default:
		return false
	}
}
func sessionHistory(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods, before int64) (json.RawMessage, *Error) {
	params := HistoryParams{SessionID: querySessionID(fields), TaskID: queryTaskID(fields), Before: before}
	if raw, ok := fields["commands"]; ok {
		if jsonv2.Unmarshal(raw, &params.Commands) != nil || string(raw) == "null" {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
		delete(fields, "commands")
	}
	if params.SessionID == "" || len(fields) != 1 && (len(fields) != 2 || params.TaskID == nil) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.History == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(methods.History(ctx, params))
}
