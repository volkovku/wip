package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type SessionContext struct {
	TestingTask *TaskSummary `json:"testing_task,omitempty"`
	View        *ContextView `json:"view,omitempty"`
	Work        *WorkTime    `json:"work,omitempty"`
	QueryIdentity
	State           string             `json:"state"`
	Branch          string             `json:"branch"`
	WorkingTree     string             `json:"working_tree"`
	Goal            string             `json:"goal"`
	Completed       int                `json:"completed"`
	Total           int                `json:"total"`
	Blocked         int                `json:"blocked"`
	Action          string             `json:"action"`
	Actor           string             `json:"actor"`
	Reason          string             `json:"reason"`
	TaskID          *int64             `json:"task_id"`
	ReviewTaskID    int64              `json:"review_task_id,omitempty"`
	DeliveryTask    *TaskSummary       `json:"delivery_task,omitempty"`
	Draft           *PlanDraft         `json:"draft,omitempty"`
	Task            *ContextTask       `json:"task"`
	Claims          []ContextClaim     `json:"claims"`
	OmittedClaims   int                `json:"omitted_claims,omitempty"`
	Blockers        []ContextBlock     `json:"blockers"`
	OmittedBlockers int                `json:"omitted_blockers,omitempty"`
	Checkpoint      *ContextCheckpoint `json:"checkpoint"`
	Source          *Source            `json:"source"`
	Checks          ContextChecks      `json:"checks"`
	Truncated       []string           `json:"truncated,omitempty"`
}

type ContextTask struct {
	TaskSummary
	Version              int64   `json:"version"`
	Claim                *Claim  `json:"claim"`
	BlockReason          *string `json:"block_reason"`
	UnmetPrerequisites   []int64 `json:"unmet_prerequisites"`
	OmittedPrerequisites int     `json:"omitted_prerequisites,omitempty"`
}

type ContextClaim struct {
	TaskID int64 `json:"task_id"`
	Claim
}

type ContextBlock struct {
	TaskID int64  `json:"task_id"`
	Reason string `json:"reason"`
}

type ContextCheckpoint struct {
	EventID          int64  `json:"event_id"`
	Revision         int64  `json:"revision"`
	BaseCommit       string `json:"base_commit"`
	InitialSnapshot  string `json:"initial_snapshot"`
	VerifiedSnapshot string `json:"verified_snapshot,omitempty"`
	VerifiedDigest   string `json:"verified_digest,omitempty"`
	TaskID           int64  `json:"task_id,omitempty"`
	TaskSnapshot     string `json:"task_snapshot,omitempty"`
	Blocker          string `json:"blocker,omitempty"`
}

type ContextChecks struct {
	Required int           `json:"required"`
	Pending  int           `json:"pending"`
	First    *PendingCheck `json:"first"`
}

type PendingCheck struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	Outcome  string `json:"outcome"`
}

func GetSessionContext(ctx context.Context, endpoint, credential, selector string, task *int64) (SessionContext, error) {
	return GetSessionContextView(ctx, endpoint, credential, selector, task, "")
}

func GetSessionContextView(ctx context.Context, endpoint, credential, selector string, task *int64, view string) (SessionContext, error) {
	id, err := uuid.Parse(selector)
	if err != nil || task != nil && *task <= 0 || view != "" && !ValidContextView(view) {
		return SessionContext{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "session.context", struct {
		SessionID string `json:"session_id"`
		TaskID    *int64 `json:"task_id,omitempty"`
		View      string `json:"view,omitempty"`
	}{selector, task, view})
	if err != nil {
		return SessionContext{}, err
	}
	var result SessionContext
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.validContext(raw, id.String(), task) || !result.validView(raw, view) {
		return SessionContext{}, ErrProtocol
	}
	return result, nil
}

func sessionContext(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	task := queryTaskID(fields)
	var view string
	if raw, ok := fields["view"]; ok {
		if json.Unmarshal(raw, &view) != nil || !ValidContextView(view) {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
		delete(fields, "view")
	}
	if id == "" || len(fields) != 1 && (len(fields) != 2 || task == nil) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if view != "" && methods.ContextView != nil {
		result, err := methods.ContextView(ctx, id, task, view)
		return timedResult(ctx, result, err)
	}
	if view != "" || methods.Context == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := methods.Context(ctx, id, task)
	return timedResult(ctx, result, err)
}

func (result SessionContext) validContext(raw json.RawMessage, id string, task *int64) bool {
	fields := object(raw)
	if !requiredValues(fields, "completed", "total", "blocked", "checks", "claims", "blockers") || fields["task"] == nil || fields["task_id"] == nil || fields["checkpoint"] == nil || fields["source"] == nil || fields["revision"] == nil || fields["approval"] == nil {
		return false
	}
	if !result.Work.valid() || !result.valid(id) || result.Goal == "" || result.Branch == "" || result.WorkingTree == "" || result.Reason == "" || !ValidActor(result.Actor) || result.Completed < 0 || result.Total < result.Completed || result.Blocked < 0 || result.Blocked > result.Total-result.Completed {
		return false
	}
	if !validDraft(fields, result.Draft, result.Revision, result.Approval) || !validTestingTask(fields, result.TestingTask, result.Action, result.Completed, result.Total) || !validReviewTaskID(fields, result.ReviewTaskID, result.Action, result.Completed, result.Total) || !validDeliveryTask(fields, result.DeliveryTask, result.Action, result.Completed, result.Total) || !validDecision(result.Revision, result.Approval, result.Draft, result.Action, result.Total, result.Completed, result.ReviewTaskID, result.DeliveryTask, result.TestingTask) {
		return false
	}
	switch result.State {
	case "finished":
		if result.Action != "finished" {
			return false
		}
	case "paused":
		if result.Action != "session-resume" {
			return false
		}
	case "open":
		if result.Action == "finished" || result.Action == "session-resume" {
			return false
		}
	default:
		return false
	}
	if !validNextTaskID(result.Action, result.TaskID) {
		return false
	}
	if task == nil {
		task = result.TaskID
		if result.ReviewTaskID != 0 {
			task = &result.ReviewTaskID
		} else if result.DeliveryTask != nil {
			task = &result.DeliveryTask.TaskID
		} else if result.TestingTask != nil {
			task = &result.TestingTask.TaskID
		}
	}
	if task != nil && (result.Task == nil || result.Task.TaskID != *task) {
		return false
	}
	if result.Task != nil && !result.Task.validContextTask(fields["task"]) {
		return false
	}
	if result.Source != nil && (result.Source.Revision == "" || result.Source.Digest == "") {
		return false
	}
	if cp := result.Checkpoint; cp != nil && (cp.EventID <= 0 || cp.Revision <= 0 || cp.BaseCommit == "" || cp.InitialSnapshot == "" || (cp.VerifiedDigest == "") != (cp.VerifiedSnapshot == "") || (cp.TaskID == 0) != (cp.TaskSnapshot == "")) {
		return false
	}
	if !result.Checks.validContextChecks(fields["checks"]) || result.Action == "verify" && result.Checks.Pending == 0 {
		return false
	}
	if len(result.Claims) > 3 || len(result.Blockers) > 3 || result.OmittedClaims < 0 || result.OmittedBlockers < 0 || len(result.Claims)+result.OmittedClaims > result.Total || len(result.Blockers)+result.OmittedBlockers != result.Blocked {
		return false
	}
	for _, claim := range result.Claims {
		if claim.TaskID <= 0 || !claim.Claim.validContextClaim() {
			return false
		}
	}
	for _, block := range result.Blockers {
		if block.TaskID <= 0 || block.Reason == "" {
			return false
		}
	}
	return true
}

func (claim Claim) validContextClaim() bool {
	return claim.StepID > 0 && ValidActor(claim.Actor)
}

func (task ContextTask) validContextTask(raw json.RawMessage) bool {
	fields := object(raw)
	if !task.TaskSummary.valid() || task.Version <= 0 || task.UnmetPrerequisites == nil || len(task.UnmetPrerequisites) > 3 || task.OmittedPrerequisites < 0 || task.OmittedPrerequisites > 0 && len(task.UnmetPrerequisites) != 3 || fields["claim"] == nil || fields["block_reason"] == nil {
		return false
	}
	if task.Claim != nil && !task.Claim.validContextClaim() || !task.validClaim(task.Claim) {
		return false
	}
	if task.Status == "blocked" && task.BlockReason == nil && len(task.UnmetPrerequisites) == 0 {
		return false
	}
	for _, id := range task.UnmetPrerequisites {
		if id <= 0 {
			return false
		}
	}
	return true
}

func (checks ContextChecks) validContextChecks(raw json.RawMessage) bool {
	fields := object(raw)
	if !requiredValues(fields, "required", "pending") || fields["first"] == nil || checks.Pending < 0 || checks.Required < checks.Pending || (checks.First == nil) != (checks.Pending == 0) {
		return false
	}
	if checks.First == nil {
		return true
	}
	first := checks.First
	return first.Position > 0 && (first.Outcome == "missing" || first.Outcome == "failed" || first.Outcome == "invalidated")
}
