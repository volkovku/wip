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

type PlanEdit struct {
	TestingTask   bool    `json:"testing_task,omitempty"`
	ReviewTask    bool    `json:"review_task,omitempty"`
	ReviewID      int64   `json:"review_id,omitempty"`
	Finding       int64   `json:"finding,omitempty"`
	Item          int64   `json:"item,omitempty"`
	Revision      int64   `json:"revision,omitempty"`
	Goal          *string `json:"goal,omitempty"`
	Description   *string `json:"description,omitempty"`
	NewName       *string `json:"new_name,omitempty"`
	Name          *string `json:"name,omitempty"`
	ExampleID     int64   `json:"example_id,omitempty"`
	CriterionID   int64   `json:"criterion_id,omitempty"`
	RequirementID int64   `json:"requirement_id,omitempty"`
	Text          *string `json:"text,omitempty"`
	Requires      int64   `json:"requires,omitempty"`
	TaskID        int64   `json:"task_id,omitempty"`
	Position      int64   `json:"position,omitempty"`
	SessionID     string  `json:"session_id"`
	Summary       *string `json:"summary,omitempty"`
	Details       *string `json:"details,omitempty"`
}

type EditResult struct {
	TestingTask   bool          `json:"testing_task,omitempty"`
	Testing       *TestingRound `json:"testing,omitempty"`
	Summary       string        `json:"summary,omitempty"`
	ReviewTask    bool          `json:"review_task,omitempty"`
	ReviewID      int64         `json:"review_id,omitempty"`
	Finding       int64         `json:"finding,omitempty"`
	ExampleID     int64         `json:"example_id,omitempty"`
	CriterionID   int64         `json:"criterion_id,omitempty"`
	RequirementID int64         `json:"requirement_id,omitempty"`
	Requires      int64         `json:"requires,omitempty"`
	PlanRevision
	TaskID int64 `json:"task_id,omitempty"`
}

type PlanEditor func(context.Context, string, PlanEdit, time.Time, json.RawMessage, int64) (json.RawMessage, error)

func (p PlanEdit) Validate(method string) error {
	if _, err := uuid.Parse(p.SessionID); err != nil {
		return err
	}
	if p.TestingTask {
		if method != "task.add" || p.ReviewID <= 0 || p != (PlanEdit{SessionID: p.SessionID, TestingTask: true, ReviewID: p.ReviewID}) {
			return errors.New("use --testing-task with only --review-id")
		}
		return nil
	}
	if p.ReviewTask || p.ReviewID != 0 || p.Finding != 0 {
		if !p.ReviewTask || method != "task.add" || p.Requires != 0 || p.ReviewID < 0 || p.Finding < 0 || (p.ReviewID == 0) != (p.Finding == 0) {
			return errors.New("use --review-task without --requires and supply both --review-id and --finding for a correction")
		}
	}
	if method == "criterion.map" {
		if p.Item <= 0 || p.Revision <= 0 || p.TaskID <= 0 || p != (PlanEdit{SessionID: p.SessionID, Item: p.Item, Revision: p.Revision, TaskID: p.TaskID}) {
			return errors.New("criterion-map requires a positive item, --task-id and --revision")
		}
		return nil
	}
	if p.Item != 0 || p.Revision != 0 {
		return errors.New("unexpected mapping fields")
	}
	if method == "plan.edit" {
		if p.Goal == nil && p.Description == nil {
			return errors.New("provide a goal or description")
		}
		if p.Goal != nil {
			if err := ValidateMarkdown(*p.Goal); err != nil {
				return errors.New("invalid goal: " + err.Error())
			}
			if strings.ContainsAny(*p.Goal, "\r\n") {
				return errors.New("goal must be one line")
			}
		}
		if p.Description != nil && *p.Description != "" {
			if err := ValidateMarkdown(*p.Description); err != nil {
				return errors.New("invalid description: " + err.Error())
			}
		}
		if p != (PlanEdit{SessionID: p.SessionID, Goal: p.Goal, Description: p.Description}) {
			return errors.New("unexpected plan fields")
		}
		return nil
	}
	if p.Goal != nil || p.Description != nil {
		return errors.New("unexpected goal or description")
	}
	if p.TaskID < 0 || p.Position < 0 || p.Requires < 0 || p.RequirementID < 0 || p.CriterionID < 0 || p.ExampleID < 0 {
		return errors.New("IDs and positions must be positive")
	}
	if strings.HasPrefix(method, "check.") {
		if p != (PlanEdit{SessionID: p.SessionID, TaskID: p.TaskID, Name: p.Name, NewName: p.NewName}) {
			return errors.New("unexpected check fields")
		}
		if method == "check.list" && p.Name == nil && p.NewName == nil {
			return nil
		}
		if p.Name == nil || (method == "check.edit") != (p.NewName != nil) {
			return errors.New("invalid check parameters")
		}
		if err := ValidateMarkdown(*p.Name); err != nil {
			return err
		}
		switch method {
		case "check.edit":
			return ValidateMarkdown(*p.NewName)
		case "check.add", "check.delete":
			return nil
		}
		return errors.New("invalid check parameters")
	}
	if p.Name != nil || p.NewName != nil {
		return errors.New("unexpected check name")
	}
	if p.Text != nil || p.RequirementID != 0 || p.CriterionID != 0 || p.ExampleID != 0 || method == "example.list" || method == "criterion.list" || method == "requirement.list" {
		if p.Position != 0 || p.Requires != 0 || p.Summary != nil || p.Details != nil {
			return errors.New("unexpected rule fields")
		}
		if p.Text != nil {
			if err := ValidateMarkdown(*p.Text); err != nil {
				return err
			}
		}
		switch method {
		case "example.add", "example.list", "example.edit", "example.delete":
			if p.CriterionID == 0 && p.RequirementID == 0 && (p.TaskID > 0 || method == "example.edit" || method == "example.delete") {
				return validateRule(method, p.TaskID, p.ExampleID, p.Text)
			}
		case "criterion.add", "criterion.edit", "criterion.delete", "criterion.list":
			if p.ExampleID == 0 && p.RequirementID == 0 && (p.TaskID > 0 || method == "criterion.edit" || method == "criterion.delete") {
				return validateRule(method, p.TaskID, p.CriterionID, p.Text)
			}
		case "requirement.add", "requirement.edit", "requirement.delete", "requirement.list":
			if p.CriterionID == 0 && p.ExampleID == 0 {
				return validateRule(method, p.TaskID, p.RequirementID, p.Text)
			}
		}
		return errors.New("invalid rule parameters")
	}
	if p.Summary != nil {
		if err := ValidateMarkdown(*p.Summary); err != nil {
			return errors.New("invalid summary: " + err.Error())
		}
		if strings.ContainsAny(*p.Summary, "\r\n") {
			return errors.New("summary must be one line")
		}
	}
	if p.Details != nil && *p.Details != "" {
		if err := ValidateMarkdown(*p.Details); err != nil {
			return errors.New("invalid details: " + err.Error())
		}
	}
	switch method {
	case "task.add":
		if p.TaskID == 0 && p.Summary != nil && p.Position == 0 {
			return nil
		}
		return errors.New("summary is required")
	case "task.edit":
		if p.TaskID > 0 && (p.Summary != nil || p.Details != nil) && p.Position == 0 && p.Requires == 0 {
			return nil
		}
		return errors.New("provide a summary or details")
	}
	if p.Summary != nil || p.Details != nil {
		return errors.New("unexpected task fields")
	}
	switch method {
	case "task.delete", "dependency.list":
		if p.TaskID > 0 && p.Position == 0 && p.Requires == 0 {
			return nil
		}
	case "task.move":
		if p.TaskID > 0 && p.Position > 0 && p.Requires == 0 {
			return nil
		}
	case "dependency.add", "dependency.remove":
		if p.TaskID > 0 && p.Position == 0 && p.Requires > 0 {
			return nil
		}
	}
	return errors.New("invalid editor parameters")
}

func EditPlan(ctx context.Context, endpoint, credential, method string, params PlanEdit) (EditResult, error) {
	if err := params.Validate(method); err != nil {
		return EditResult{}, err
	}
	session, _ := uuid.Parse(params.SessionID)
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return EditResult{}, err
	}
	var result EditResult
	approval := "pending"
	if params.ReviewTask || params.TestingTask {
		approval = "approved"
	}
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(session.String()) || result.Approval != approval || !result.matches(method, params) {
		return EditResult{}, ErrProtocol
	}
	return result, nil
}

func planEdit(ctx context.Context, method string, fields map[string]json.RawMessage, write PlanEditor, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	var params PlanEdit
	for key, raw := range fields {
		switch key {
		case "testing_task":
			if method != "task.add" || jsonv2.Unmarshal(raw, &params.TestingTask) != nil || !params.TestingTask {
				return nil, invalid
			}
		case "review_task":
			if method != "task.add" || string(raw) == "null" || jsonv2.Unmarshal(raw, &params.ReviewTask) != nil {
				return nil, invalid
			}
		case "review_id":
			if jsonv2.Unmarshal(raw, &params.ReviewID) != nil || params.ReviewID <= 0 {
				return nil, invalid
			}
		case "finding":
			if jsonv2.Unmarshal(raw, &params.Finding) != nil || params.Finding <= 0 {
				return nil, invalid
			}
		case "item":
			if jsonv2.Unmarshal(raw, &params.Item) != nil || params.Item <= 0 {
				return nil, invalid
			}
		case "revision":
			if jsonv2.Unmarshal(raw, &params.Revision) != nil || params.Revision <= 0 {
				return nil, invalid
			}
		case "example_id":
			if jsonv2.Unmarshal(raw, &params.ExampleID) != nil || params.ExampleID <= 0 {
				return nil, invalid
			}
		case "criterion_id":
			if jsonv2.Unmarshal(raw, &params.CriterionID) != nil || params.CriterionID <= 0 {
				return nil, invalid
			}
		case "requirement_id":
			if jsonv2.Unmarshal(raw, &params.RequirementID) != nil || params.RequirementID <= 0 {
				return nil, invalid
			}
		case "new_name":
			if jsonv2.Unmarshal(raw, &params.NewName) != nil || params.NewName == nil {
				return nil, invalid
			}
		case "name":
			if jsonv2.Unmarshal(raw, &params.Name) != nil || params.Name == nil {
				return nil, invalid
			}
		case "text":
			if jsonv2.Unmarshal(raw, &params.Text) != nil || params.Text == nil {
				return nil, invalid
			}
		case "task_id":
			if jsonv2.Unmarshal(raw, &params.TaskID) != nil || params.TaskID <= 0 {
				return nil, invalid
			}
		case "requires":
			if jsonv2.Unmarshal(raw, &params.Requires) != nil || params.Requires <= 0 {
				return nil, invalid
			}
		case "position":
			if jsonv2.Unmarshal(raw, &params.Position) != nil || params.Position <= 0 {
				return nil, invalid
			}
		case "session_id":
			params.SessionID = querySessionID(fields)
		case "goal":
			if jsonv2.Unmarshal(raw, &params.Goal) != nil || params.Goal == nil {
				return nil, invalid
			}
		case "description":
			if jsonv2.Unmarshal(raw, &params.Description) != nil || params.Description == nil {
				return nil, invalid
			}
		case "summary":
			if jsonv2.Unmarshal(raw, &params.Summary) != nil || params.Summary == nil {
				return nil, invalid
			}
		case "details":
			if jsonv2.Unmarshal(raw, &params.Details) != nil || params.Details == nil {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
	if err := params.Validate(method); err != nil {
		return nil, invalid
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := write(ctx, method, params, started, id, invocation)
	if (params.ReviewTask || params.TestingTask) && err != ErrInvalidPlan {
		return stepResult(result, err)
	}
	switch err {
	case ErrTaskNotFound, ErrTaskTooLarge:
		return stepResult(nil, err)
	case ErrInvalidDependency:
		return nil, &Error{CodeInvalidDependency, err.Error()}
	case ErrCheckNotFound:
		return nil, &Error{CodeCheckNotFound, err.Error()}
	case ErrDuplicateCheck:
		return nil, &Error{CodeDuplicateCheck, err.Error()}
	case ErrDuplicateDependency:
		return nil, &Error{CodeDuplicateDependency, err.Error()}
	case ErrDependencyCycle:
		return nil, &Error{CodeDependencyCycle, err.Error()}
	case ErrExampleNotFound:
		return nil, &Error{CodeExampleNotFound, err.Error()}
	case ErrUnmappedItemNotFound:
		return nil, &Error{CodeUnmappedItemNotFound, err.Error()}
	case ErrCriterionNotFound:
		return nil, &Error{CodeCriterionNotFound, err.Error()}
	case ErrRequirementNotFound:
		return nil, &Error{CodeRequirementNotFound, err.Error()}
	case ErrDependencyNotFound:
		return nil, &Error{CodeDependencyNotFound, err.Error()}
	case ErrLinkedTask:
		return nil, &Error{CodeLinkedTask, err.Error()}
	case ErrInvalidPosition:
		return nil, &Error{CodeInvalidPosition, ErrInvalidPosition.Error()}
	}
	return planResult(result, err)
}

var ErrCheckNotFound = errors.New("check not found")
var ErrDuplicateCheck = errors.New("check already exists")
var ErrInvalidPosition = errors.New("invalid position in plan")
var ErrInvalidDependency = errors.New("task cannot require itself")
var ErrDuplicateDependency = errors.New("dependency already exists")
var ErrDependencyCycle = errors.New("dependency creates a cycle")
var ErrLinkedTask = errors.New("remove dependencies involving this task first")

var ErrDependencyNotFound = errors.New("dependency not found")

var ErrRequirementNotFound = errors.New("requirement not found")

func validateRule(method string, task, id int64, text *string) error {
	_, action, _ := strings.Cut(method, ".")
	switch action {
	case "add":
		if id == 0 && text != nil {
			return nil
		}
	case "edit":
		if task == 0 && id > 0 && text != nil {
			return nil
		}
	case "delete":
		if task == 0 && id > 0 && text == nil {
			return nil
		}
	case "list":
		if id == 0 && text == nil {
			return nil
		}
	}
	return errors.New("invalid rule parameters")
}

func (r EditResult) matches(method string, p PlanEdit) bool {
	if r.TestingTask != p.TestingTask || !r.TestingTask && (r.Testing != nil || r.Summary != "") {
		return false
	}
	if r.TestingTask && (r.Testing == nil || r.Testing.Attempt != nil || !r.Testing.valid("open", r.Summary) || r.Testing.ReviewID != p.ReviewID || r.ActiveRevision != 0) {
		return false
	}
	if r.ReviewTask != p.ReviewTask || r.ReviewID != p.ReviewID || r.Finding != p.Finding || r.ReviewTask && r.ActiveRevision != 0 {
		return false
	}
	if method == "plan.edit" {
		return r.ExampleID == 0 && r.TaskID == 0 && r.CriterionID == 0 && r.RequirementID == 0 && r.Requires == 0
	}
	if strings.HasPrefix(method, "example.") {
		return r.ExampleID > 0 && (p.ExampleID == 0 || p.ExampleID == r.ExampleID) && r.Requires == 0 && r.CriterionID == 0 && r.RequirementID == 0 && r.TaskID > 0 && (p.TaskID == 0 || p.TaskID == r.TaskID)
	}
	if r.ExampleID != 0 {
		return false
	}
	if strings.HasPrefix(method, "criterion.") {
		return r.CriterionID > 0 && (p.CriterionID == 0 || r.CriterionID == p.CriterionID) && r.Requires == 0 && r.RequirementID == 0 && r.TaskID > 0 && (p.TaskID == 0 || r.TaskID == p.TaskID)
	}
	if r.CriterionID != 0 {
		return false
	}
	if strings.HasPrefix(method, "requirement.") {
		return r.RequirementID > 0 && (p.RequirementID == 0 || p.RequirementID == r.RequirementID) && r.Requires == 0 && r.TaskID >= 0 && (method != "requirement.add" || p.TaskID == r.TaskID)
	}
	if strings.HasPrefix(method, "check.") {
		return r.Requires == 0 && r.RequirementID == 0 && r.TaskID == p.TaskID
	}
	return r.Requires == p.Requires && r.RequirementID == 0 && r.TaskID > 0 && (p.TaskID == 0 || r.TaskID == p.TaskID)
}

var ErrUnmappedItemNotFound = errors.New("unmapped item not found. Run wip plan-validate for the current items")
var ErrCriterionNotFound = errors.New("criterion not found")
var ErrExampleNotFound = errors.New("example not found")
