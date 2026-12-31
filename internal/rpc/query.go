package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"uuid"
)

type QueryFinish func(context.Context, *Error, int) error
type Invocation struct {
	ID     int64
	Finish QueryFinish
}
type QueryTracker func(context.Context, string, string, *int64, *string, bool, time.Time) (Invocation, error)

func querySessionID(fields map[string]json.RawMessage) string {
	var selector string
	if !nonblank(fields["session_id"], &selector) {
		return ""
	}
	id, err := uuid.Parse(selector)
	if err != nil {
		return ""
	}
	return id.String()
}

func beginQuery(ctx context.Context, track QueryTracker, method string, fields map[string]json.RawMessage, started time.Time) (Invocation, *Error) {
	session := querySessionID(fields)
	if track == nil || session == "" {
		return Invocation{}, nil
	}
	var task *int64
	var actor *string
	if strings.HasPrefix(method, "check.") || strings.HasPrefix(method, "dependency.") || strings.HasPrefix(method, "requirement.") || strings.HasPrefix(method, "example.") || strings.HasPrefix(method, "criterion.") || strings.HasPrefix(method, "task.") || method == "session.context" || method == "session.history" || method == "step.start" || method == "comment.add" || method == "decision.add" {
		task = queryTaskID(fields)
		if method == "step.start" {
			count := 0
			for _, selector := range []string{"delivery_task", "review_task", "testing_task"} {
				if fields[selector] == nil {
					continue
				}
				task = nil
				count++
				if fields["task_id"] == nil && count == 1 {
					task = positiveID(fields[selector])
				}
			}
		}
	}
	if method == "plan.approve" || method == "plan.reject" || method == "plan.discard" {
		actor = taskActor(fields)
		if _, ok := fields["actor"]; !ok {
			owner := "owner"
			actor = &owner
		}
	}
	if method == "step.start" || method == "session.pause" || method == "session.resume" || method == "session.finish" || method == "decision.add" || method == "comment.add" || method == "task.start" || method == "task.done" || method == "task.reopen" || method == "task.block" || method == "task.unblock" {
		actor = taskActor(fields)
	}
	switch method {
	case "usage.add":
		if report, err := ParseUsage(fields["report"]); err == nil {
			actor, task = &report.Actor, report.TaskID
			ctx = context.WithValue(ctx, stepKey{}, report.StepID)
		}
	case "checkpoint.patch", "checkpoint.set", "task.handoff", "task.check", "session.verify", "session.review", "task.review", "correction.add", "correction.check":
		report := object(fields["report"])
		if method == "checkpoint.set" || method == "checkpoint.patch" {
			task = queryTaskID(report)
		}
		if reporter := report["reporter"]; reporter != nil {
			actor = taskActor(map[string]json.RawMessage{"actor": reporter})
		}
	}
	finish, err := track(ctx, session, strings.Replace(method, ".", "-", 1), task, actor, method == "session.stats" || method == "session.history" && string(fields["commands"]) == "true", started)
	if errors.Is(err, ErrSessionNotFound) {
		return Invocation{}, nil
	}
	if err != nil {
		return Invocation{}, &Error{CodeInternalError, "Could not record query"}
	}
	return finish, nil
}

func queryResult(value any, err error) (json.RawMessage, *Error) {
	if err != nil {
		if !errors.Is(err, ErrCheckpointNotFound) && !errors.Is(err, ErrSessionNotFound) && !errors.Is(err, ErrPlanNotFound) && !errors.Is(err, ErrTaskNotFound) {
			return nil, &Error{CodeInternalError, "Could not read query"}
		}
		return stepResult(nil, err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not encode query"}
	}
	return data, nil
}

func (q QueryIdentity) valid(session string) bool {
	if q.SessionID != session || !validProjectID(q.ProjectID) {
		return false
	}
	if q.Revision == nil {
		return q.Approval == nil
	}
	return q.Approval != nil && (PlanRevision{StartResult: q.StartResult, Revision: *q.Revision, Approval: *q.Approval}).valid(session)
}

func (draft PlanDraft) validQuestionState() bool {
	return draft.QuestionState == "" || draft.Approval == "pending" && (draft.QuestionState == "answer" || draft.QuestionState == "revise")
}

func validDraft(fields map[string]json.RawMessage, draft *PlanDraft, revision *int64, approval *string) bool {
	if fields["draft"] == nil {
		return draft == nil
	}
	delete(fields, "draft")
	return draft != nil && draft.validQuestionState() && revision != nil && approval != nil && *approval == "approved" && draft.Revision > *revision && (draft.Approval == "pending" && draft.Reason == "" || draft.Approval == "rejected" && draft.Reason != "")
}

func validReviewTaskID(fields map[string]json.RawMessage, id int64, action string, completed, total int) bool {
	if fields["review_task_id"] == nil {
		return id == 0
	}
	delete(fields, "review_task_id")
	return id > 0 && completed < total && (action == "review" || action == "verify" || action == "task-review" || action == "correct")
}

func validDeliveryTask(fields map[string]json.RawMessage, task *TaskSummary, action string, completed, total int) bool {
	if fields["delivery_task"] == nil {
		return task == nil
	}
	delete(fields, "delivery_task")
	if task == nil || task.Delivery == nil || !task.valid() || completed >= total {
		return false
	}
	switch action {
	case "step-start":
		return task.Status == "open"
	case "step-finish":
		return task.Status == "active"
	case "session-resume", "draft-decision", "answer", "revise", "verify", "blocked", "task-review", "correct":
		return task.Status == "active" || task.Status == "open"
	}
	return false
}

func validDecision(revision *int64, approval *string, draft *PlanDraft, action string, total, completed int, reviewTaskID int64, delivery, testing *TaskSummary) bool {
	if testing != nil && (delivery != nil || reviewTaskID != 0 || draft != nil && action != "session-resume" && action != "blocked" && action != "draft-decision" && action != "answer" && action != "revise") {
		return false
	}
	if revision == nil {
		return approval == nil && total == 0 && completed == 0 && (action == "import" || action == "finished" || action == "session-resume")
	}
	if *revision <= 0 || approval == nil || total < 0 {
		return false
	}
	switch action {
	case "finished", "session-resume":
		return *approval == "pending" || *approval == "approved" || *approval == "rejected"
	case "answer", "revise":
		return *approval == "pending" || *approval == "approved" && draft != nil && draft.QuestionState == action
	case "approve":
		return *approval == "pending"
	case "correct":
		if *approval == "approved" {
			return completed == total || completed > 0 || reviewTaskID > 0
		}
		return *approval == "rejected"
	case "task-review":
		return *approval == "approved" && completed > 0
	case "verify", "review":
		return *approval == "approved" && (completed == total || reviewTaskID > 0 && completed+1 == total || action == "verify" && (delivery != nil || testing != nil))
	case "step-start", "step-finish", "draft-decision":
		return *approval == "approved" && (completed == total && action != "step-start" || delivery != nil || testing != nil)
	case "session-finish":
		return *approval == "approved" && completed == total
	case "blocked":
		return *approval == "approved"
	case "start", "resume", "continue":
		return *approval == "approved" && completed < total
	}
	return false
}

// JSON null otherwise decodes to the same Go value as a valid zero or empty string.
func requiredValues(fields map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if fields[key] == nil || string(fields[key]) == "null" {
			return false
		}
	}
	return true
}
