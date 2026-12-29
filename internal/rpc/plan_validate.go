package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"strings"
	"uuid"
)

type PlanValidationParams struct {
	SessionID string  `json:"session_id"`
	Markdown  *string `json:"markdown,omitempty"`
}

type PlanValidation struct {
	Answers   []Answer   `json:"answers,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	StartResult
	Revision       int64            `json:"revision,omitempty"`
	Approval       string           `json:"approval,omitempty"`
	ActiveRevision int64            `json:"active_revision,omitempty"`
	Status         string           `json:"status"`
	Tasks          []ValidationTask `json:"tasks"`
	SessionChecks  []string         `json:"session_checks"`
	Unmapped       string           `json:"unmapped,omitempty"`
	UnmappedItems  []UnmappedItem   `json:"unmapped_items,omitempty"`
	Diagnostic     string           `json:"diagnostic,omitempty"`
}

type UnmappedItem struct {
	Item int    `json:"item"`
	Text string `json:"text"`
}

type ValidationTask struct {
	Requires []int64  `json:"requires,omitempty"`
	TaskID   int64    `json:"task_id"`
	Summary  string   `json:"summary"`
	Criteria []Rule   `json:"criteria"`
	Checks   []string `json:"checks"`
}

type PlanValidator func(context.Context, PlanValidationParams) (PlanValidation, error)

// PlanIssue identifies a failed import check without changing its RPC code.
type PlanIssue struct {
	Location string
	Err      error
}

func (i PlanIssue) Error() string { return i.Err.Error() }
func (i PlanIssue) Unwrap() error { return i.Err }

func ValidatePlan(ctx context.Context, endpoint, credential string, params PlanValidationParams) (PlanValidation, error) {
	if params.Markdown != nil {
		if err := ValidateMarkdown(*params.Markdown); err != nil {
			return PlanValidation{}, err
		}
	}
	id, err := uuid.Parse(params.SessionID)
	if err != nil {
		return PlanValidation{}, err
	}
	raw, err := call(ctx, endpoint, credential, "plan.validate", params)
	if err != nil {
		return PlanValidation{}, err
	}
	var result PlanValidation
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(id.String(), params.Markdown == nil) {
		return PlanValidation{}, ErrProtocol
	}
	return result, nil
}

func (r PlanValidation) valid(session string, stored bool) bool {
	if r.SessionID != session || !validProjectID(r.ProjectID) || r.Tasks == nil || r.SessionChecks == nil {
		return false
	}
	if stored {
		revision := PlanRevision{StartResult: r.StartResult, Revision: r.Revision, Approval: r.Approval, ActiveRevision: r.ActiveRevision}
		if !revision.valid(session) || r.Approval == "discarded" || r.Approval == "approved" && (r.ActiveRevision != 0 || r.Status != "ready") {
			return false
		}
	} else if r.Revision != 0 || r.Approval != "" || r.ActiveRevision != 0 {
		return false
	}
	ids := make(map[int64]bool, len(r.Tasks))
	for _, task := range r.Tasks {
		if ids[task.TaskID] {
			return false
		}
		ids[task.TaskID] = true
	}
	for _, task := range r.Tasks {
		if task.TaskID <= 0 || task.Summary == "" || task.Criteria == nil || task.Checks == nil {
			return false
		}
		if !stored && task.Requires != nil {
			return false
		}
		for _, id := range task.Requires {
			if !ids[id] || id == task.TaskID {
				return false
			}
		}
		for _, criterion := range task.Criteria {
			if criterion.ID <= 0 || criterion.Text == "" {
				return false
			}
		}
	}
	if !validQuestions(r.Questions) || !answersMatch(r.Questions, r.Answers) || !stored && r.Answers != nil || (r.Status == "questions") != (len(r.Questions) > 0) {
		return false
	}
	if r.Status == "questions" && r.Unmapped == "" {
		return r.Diagnostic == "" && r.UnmappedItems == nil
	}
	if r.Status == "ready" {
		return r.Unmapped == "" && r.Diagnostic == "" && r.UnmappedItems == nil
	}
	if r.Status != "unresolved" && r.Status != "questions" || r.Unmapped == "" || r.Diagnostic == "" {
		return false
	}
	for i, entry := range r.UnmappedItems {
		if entry.Item != i+1 || strings.TrimSpace(entry.Text) == "" {
			return false
		}
	}
	return stored && len(r.UnmappedItems) > 0 || !stored && r.UnmappedItems == nil
}

func planValidate(ctx context.Context, fields map[string]json.RawMessage, validate PlanValidator) (json.RawMessage, *Error) {
	params := PlanValidationParams{SessionID: querySessionID(fields)}
	if len(fields) != 1 || params.SessionID == "" {
		file, rejection := planFileParams(fields)
		if rejection != nil {
			return nil, rejection
		}
		params.Markdown = &file.Markdown
	}
	if validate == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := validate(ctx, params)
	if err != nil {
		_, rejection := planResult(nil, err)
		var issue PlanIssue
		errors.As(err, &issue)
		switch rejection.Code {
		case CodePlanNotFound:
			rejection.Message = "No plan. Add a task or import a plan first."
			return nil, rejection
		case CodeInvalidPlan:
			rejection.Message = "Check the heading and section format in docs/WORKFLOW.md."
			if strings.HasSuffix(issue.Location, "Checks") {
				rejection.Message = "Use a nonempty list with one check name per item."
			}
			if strings.HasSuffix(issue.Location, "Requires") {
				rejection.Message = "Use a nonempty list with one task ID per item."
			}
		case CodeDuplicatePlanID:
			if strings.HasPrefix(issue.Location, "Question ") {
				rejection.Message = "Duplicate ID. Give each Question a unique ID."
				break
			}
			rejection.Message = "Duplicate ID. Give each Task, Requirement or Criterion a unique ID within its kind."
		case CodeTaskNotFound:
			rejection.Message = "Restore the missing task or correct its ID."
		case CodeInvalidDependency, CodeDuplicateDependency, CodeDependencyCycle:
			rejection.Message += ". Edit the list to remove the conflicting dependency."
		case CodeLegacyPlan:
			rejection.Message = "Checklists are for first import only. Run plan-export and edit the explicit task IDs."
		case CodeActiveTask:
			rejection.Message = "Keep the active task in the plan or finish its open steps first."
		case CodeRetiredTask:
			rejection.Message = "Retired task ID. Assign a new ID to the task."
		case CodePlanTooLarge:
			rejection.Message += ". Shorten the plan or split it into smaller sessions."
		case CodeScopeClosed:
			rejection.Message = "Session closed. Select an open session."
		case CodeSessionNotFound:
			rejection.Message = "Session not found. Check --session-id."
		}
		if issue.Location != "" {
			rejection.Message = issue.Location + ". " + rejection.Message
		}
		if rejection.Code != CodeSessionNotFound && rejection.Code != CodeInternalError {
			rejection.Message = "Invalid plan. " + rejection.Message
		}
		return nil, rejection
	}
	return planResult(json.Marshal(result))
}
