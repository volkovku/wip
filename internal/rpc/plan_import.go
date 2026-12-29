package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

type PlanImportParams struct {
	SessionID string `json:"session_id"`
	Markdown  string `json:"markdown"`
}
type PlanRevision struct {
	StartResult
	ActiveRevision int64  `json:"active_revision,omitempty"`
	Revision       int64  `json:"revision"`
	Approval       string `json:"approval"`
}
type PlanDraft struct {
	Revision      int64  `json:"revision"`
	Approval      string `json:"approval"`
	Reason        string `json:"reason,omitempty"`
	QuestionState string `json:"question_state,omitempty"`
}
type PlanImporter func(context.Context, PlanImportParams, time.Time, json.RawMessage) (json.RawMessage, error)

var ErrInvalidPlan = errors.New("invalid plan Markdown")
var ErrQuestions = errors.New("question revisions require a new plan without questions before approval")
var ErrUnmappedCriteria = errors.New("unmapped criteria. Run wip plan-validate and use criterion-map with explicit task IDs before approval")
var ErrDuplicatePlanID = errors.New("duplicate plan ID")
var ErrActiveTask = errors.New("active task")
var ErrRetiredTask = errors.New("retired task")
var ErrLegacyPlan = errors.New("legacy plan already imported")
var ErrLegacyTaskConflict = errors.New("legacy task IDs conflict with existing tasks. Import a plan with explicit IDs")
var ErrPlanTooLarge = errors.New("plan exceeds 8 MiB RPC response limit")

func ImportPlan(ctx context.Context, endpoint, credential string, params PlanImportParams) (PlanRevision, error) {
	if err := ValidateMarkdown(params.Markdown); err != nil {
		return PlanRevision{}, err
	}
	id, err := uuid.Parse(params.SessionID)
	if err != nil {
		return PlanRevision{}, err
	}
	raw, err := call(ctx, endpoint, credential, "plan.import", params)
	if err != nil {
		return PlanRevision{}, err
	}
	var result PlanRevision
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(id.String()) || result.Approval != "pending" {
		return PlanRevision{}, ErrProtocol
	}
	return result, nil
}

func (r PlanRevision) valid(session string) bool {
	return r.SessionID == session && validProjectID(r.ProjectID) && r.Revision > 0 && r.ActiveRevision >= 0 && r.ActiveRevision < r.Revision && (r.Approval == "pending" || r.Approval == "approved" || r.Approval == "rejected" || r.Approval == "discarded" && r.ActiveRevision > 0)
}

func planImport(ctx context.Context, fields map[string]json.RawMessage, importer PlanImporter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	params, rejection := planFileParams(fields)
	if rejection != nil {
		return nil, rejection
	}
	if importer == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return planResult(importer(ctx, params, started, id))
}

func planFileParams(fields map[string]json.RawMessage) (PlanImportParams, *Error) {
	var params PlanImportParams
	if len(fields) != 2 || !nonblank(fields["session_id"], &params.SessionID) || jsonv2.Unmarshal(fields["markdown"], &params.Markdown) != nil {
		return params, &Error{CodeInvalidParams, "Invalid params"}
	}
	if err := ValidateMarkdown(params.Markdown); err != nil {
		return params, &Error{CodeInvalidParams, err.Error()}
	}
	selector, err := uuid.Parse(params.SessionID)
	if err != nil {
		return params, &Error{CodeInvalidParams, "Invalid params"}
	}
	params.SessionID = selector.String()
	return params, nil
}

func planResult(result json.RawMessage, err error) (json.RawMessage, *Error) {
	switch {
	case err == nil:
		return result, nil
	case errors.Is(err, ErrPlanTooLarge):
		return nil, &Error{CodePlanTooLarge, ErrPlanTooLarge.Error()}
	case errors.Is(err, ErrTaskTooLarge):
		return nil, &Error{CodeTaskTooLarge, ErrTaskTooLarge.Error()}
	case errors.Is(err, ErrPlanNotFound):
		return nil, &Error{CodePlanNotFound, "No plan"}
	case errors.Is(err, ErrApprovalRequired):
		return nil, &Error{CodeApprovalRequired, "Plan approval required before starting a draft"}
	case errors.Is(err, ErrStaleRevision):
		return nil, &Error{CodeStaleRevision, ErrStaleRevision.Error()}
	case errors.Is(err, ErrRevisionNotFound):
		return nil, &Error{CodeRevisionNotFound, "Revision not found"}
	case errors.Is(err, ErrLegacyTaskConflict):
		return nil, &Error{CodeLegacyTaskConflict, ErrLegacyTaskConflict.Error()}
	case errors.Is(err, ErrLegacyPlan):
		return nil, &Error{CodeLegacyPlan, "Export the current plan and edit its explicit IDs"}
	case errors.Is(err, ErrActiveTask):
		return nil, &Error{CodeActiveTask, "Cannot remove a task with an unfinished step"}
	case errors.Is(err, ErrRetiredTask):
		return nil, &Error{CodeRetiredTask, "Retired task ID"}
	case errors.Is(err, ErrDuplicatePlanID):
		return nil, &Error{CodeDuplicatePlanID, "Duplicate plan ID"}
	case errors.Is(err, ErrTaskNotFound):
		return nil, &Error{CodeTaskNotFound, "Dependency task not found"}
	case errors.Is(err, ErrInvalidDependency):
		return nil, &Error{CodeInvalidDependency, err.Error()}
	case errors.Is(err, ErrDuplicateDependency):
		return nil, &Error{CodeDuplicateDependency, err.Error()}
	case errors.Is(err, ErrDependencyCycle):
		return nil, &Error{CodeDependencyCycle, err.Error()}
	case errors.Is(err, ErrQuestions):
		return nil, &Error{CodeQuestions, ErrQuestions.Error()}
	case errors.Is(err, ErrUnmappedCriteria):
		return nil, &Error{CodeUnmappedCriteria, ErrUnmappedCriteria.Error()}
	case errors.Is(err, ErrInvalidPlan):
		return nil, &Error{CodeInvalidPlan, "Invalid plan Markdown"}
	case errors.Is(err, ErrSessionNotFound):
		return nil, &Error{CodeSessionNotFound, "Session not found"}
	case errors.Is(err, ErrScopeClosed):
		return nil, &Error{CodeScopeClosed, "Session closed"}
	default:
		return nil, &Error{CodeInternalError, "Could not process plan"}
	}
}

func ValidateMarkdown(markdown string) error {
	if len(markdown) > MaxIssueBytes {
		return errors.New("plan exceeds 1 MiB")
	}
	return validatePlanText(markdown, "plan")
}

func validatePlanText(markdown, label string) error {
	if !utf8.ValidString(markdown) {
		return errors.New(label + " must be valid UTF-8")
	}
	if strings.TrimSpace(markdown) == "" {
		return errors.New(label + " cannot be blank")
	}
	if !safePlanText(markdown) {
		return errors.New(label + " contains unsafe control characters")
	}
	return nil
}
func safePlanText(markdown string) bool {
	if !utf8.ValidString(markdown) {
		return false
	}
	for i, r := range markdown {
		if r == '\n' || r == '\t' || r == '\r' && i+1 < len(markdown) && markdown[i+1] == '\n' {
			continue
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}
