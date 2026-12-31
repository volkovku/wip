package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"uuid"

	jsonv2 "encoding/json/v2"
)

type SessionExporter func(context.Context, string) (SessionExport, error)

type SessionExport struct {
	Work              *WorkTime         `json:"work,omitempty"`
	ActiveCorrections []CorrectionState `json:"active_corrections"`
	AgentReports      bool              `json:"agent_reports"`
	CurrentSource     *Source           `json:"current_source"`
	Evidence          []ExportEvidence  `json:"evidence"`
	StartResult
	Branch      string                `json:"branch"`
	WorkingTree string                `json:"working_tree"`
	State       string                `json:"state"`
	Plan        *ExportPlanDefinition `json:"plan"`
	Tasks       []ExportTask          `json:"tasks"`
	Decisions   []ExportDecision      `json:"decisions"`
	Next        SessionNext           `json:"next"`
	Checkpoint  *ExportCheckpoint     `json:"checkpoint"`
}

type ExportEvidence struct {
	EventID         int64            `json:"event_id"`
	TaskID          *int64           `json:"task_id,omitempty"`
	Revision        int64            `json:"revision"`
	Current         bool             `json:"current"`
	Check           *CheckReport     `json:"check_report,omitempty"`
	TaskReview      *TaskReview      `json:"task_review,omitempty"`
	Review          *ReviewReport    `json:"review,omitempty"`
	Correction      *CorrectionBatch `json:"correction_batch,omitempty"`
	CorrectionCheck *CorrectionCheck `json:"correction_check,omitempty"`
}

type ExportPlanDefinition struct {
	Revision int64  `json:"revision"`
	Approval string `json:"approval"`
	Markdown string `json:"markdown"`
}

type ExportTask struct {
	TaskSummary
	TestingAttempts    []ReviewAttempt `json:"testing_attempts,omitempty"`
	BlockReason        *string         `json:"block_reason"`
	UnmetPrerequisites []int64         `json:"unmet_prerequisites"`
	Claim              *Claim          `json:"claim"`
	Handoff            *Handoff        `json:"handoff"`
}

type ExportDecision struct {
	EventID int64  `json:"event_id"`
	TaskID  *int64 `json:"task_id,omitempty"`
	Actor   string `json:"actor"`
	Text    string `json:"text"`
	Reason  string `json:"reason,omitempty"`
}

type ExportCheckpoint struct {
	EventID         int64             `json:"event_id"`
	EarlierRevision bool              `json:"earlier_revision"`
	Report          *CheckpointReport `json:"report"`
}

func ExportSession(ctx context.Context, endpoint, credential, session string) (SessionExport, error) {
	id, err := uuid.Parse(session)
	if err != nil {
		return SessionExport{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "session.export", struct {
		SessionID string `json:"session_id"`
	}{session})
	if err != nil {
		return SessionExport{}, err
	}
	var result SessionExport
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(raw, id.String()) {
		return SessionExport{}, ErrProtocol
	}
	return result, nil
}

func sessionExport(ctx context.Context, fields map[string]json.RawMessage, read SessionExporter) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	report, err := read(ctx, id)
	if errors.Is(err, ErrExportTooLarge) {
		return nil, nil
	}
	return timedResult(ctx, report, err)
}

var ErrExportTooLarge = errors.New("session export exceeds 8 MiB")

// Stop accumulating rows once even the unwrapped payload cannot fit. Dispatch
// still checks the exact encoded result, request ID and newline.
type ExportBudget int

func (size *ExportBudget) Add(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	*size += ExportBudget(len(raw))
	if *size > maxBodyBytes {
		return ErrExportTooLarge
	}
	return nil
}

func (r SessionExport) valid(raw json.RawMessage, id string) bool {
	fields := object(raw)
	if fields["work"] != nil {
		delete(fields, "work")
	}
	if !r.Work.valid() || len(fields) != 14 || !requiredValues(fields, "agent_reports", "tasks", "decisions", "active_corrections", "evidence", "next") || fields["checkpoint"] == nil || fields["plan"] == nil || fields["current_source"] == nil || !r.AgentReports || r.SessionID != id || !validProjectID(r.ProjectID) || strings.TrimSpace(r.Branch) == "" || strings.TrimSpace(r.WorkingTree) == "" {
		return false
	}
	next := r.Next
	if next.StartResult != r.StartResult || !next.validNext(fields["next"], id) || len(r.Tasks) != next.Total {
		return false
	}
	if r.State != "open" && r.State != "paused" && r.State != "finished" || (r.State == "finished") != (next.Action == "finished") || (r.State == "paused") != (next.Action == "session-resume") {
		return false
	}
	if (r.Plan == nil) != (next.Revision == nil) || r.Plan != nil && (r.Plan.Revision != *next.Revision || r.Plan.Approval != *next.Approval || r.Plan.Markdown == "") {
		return false
	}
	if r.Checkpoint != nil {
		cp := r.Checkpoint
		saved, err := DecodeCheckpointReport(object(fields["checkpoint"])["report"])
		if err != nil || cp.EventID <= saved.IfEventID || cp.EarlierRevision != (next.Revision == nil || saved.Revision != *next.Revision) {
			return false
		}
	}
	seen := map[int64]bool{}
	closed := 0
	for _, task := range r.Tasks {
		if !task.TaskSummary.valid() || task.Testing != nil && task.Claim != nil || seen[task.TaskID] || task.Handoff != nil && !task.Handoff.valid() {
			return false
		}
		if !task.validTestingAttempts() {
			return false
		}
		seen[task.TaskID] = true
		if task.Status == "closed" {
			closed++
		}
	}
	if closed != next.Completed || next.TaskID != nil && !seen[*next.TaskID] || next.DeliveryTask != nil && !seen[next.DeliveryTask.TaskID] || next.TestingTask != nil && !seen[next.TestingTask.TaskID] {
		return false
	}
	var items []json.RawMessage
	if json.Unmarshal(fields["evidence"], &items) != nil || len(items) != len(r.Evidence) {
		return false
	}
	var last int64
	for i, item := range r.Evidence {
		if item.EventID <= last || item.Revision <= 0 || item.Current && (next.Revision == nil || item.Revision != *next.Revision) || !item.valid(object(items[i])) {
			return false
		}
		last = item.EventID
	}
	return true
}

func (task ExportTask) validTestingAttempts() bool {
	if task.Testing == nil || task.Testing.Attempt == nil {
		return task.TestingAttempts == nil
	}
	if len(task.TestingAttempts) == 0 || task.TestingAttempts[len(task.TestingAttempts)-1] != *task.Testing.Attempt {
		return false
	}
	var last int64
	for i, attempt := range task.TestingAttempts {
		state := "closed"
		if i == len(task.TestingAttempts)-1 && task.Status == "active" {
			state = "active"
		}
		if attempt.StepID <= last || !attempt.valid(state, true) {
			return false
		}
		last = attempt.StepID
	}
	return true
}

func (item ExportEvidence) valid(fields map[string]json.RawMessage) bool {
	if !requiredValues(fields, "current", "event_id", "revision") {
		return false
	}
	if item.TaskID != nil {
		if *item.TaskID <= 0 {
			return false
		}
		delete(fields, "task_id")
	}
	if len(fields) != 4 {
		return false
	}
	switch {
	case item.Check != nil:
		check, err := ParseCheck(fields["check_report"])
		return err == nil && check.Revision == item.Revision
	case item.TaskReview != nil:
		review, err := ParseTaskReview(fields["task_review"])
		return err == nil && item.TaskID != nil && review.Revision == item.Revision
	case item.Review != nil:
		review, err := ParseReview(fields["review"])
		return err == nil && item.TaskID == nil && review.Revision == item.Revision
	case item.Correction != nil:
		batch, err := ParseCorrectionBatch(fields["correction_batch"])
		return err == nil && batch.Revision == item.Revision
	case item.CorrectionCheck != nil:
		check, err := ParseCorrectionCheck(fields["correction_check"])
		return err == nil && check.Revision == item.Revision
	}
	return false
}
