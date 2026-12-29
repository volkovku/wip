package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"strings"
)

type PlanScope struct {
	Answers   []Answer   `json:"answers,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	PlanRevision
	Draft              *PlanDraft `json:"draft,omitempty"`
	Goal               string     `json:"goal"`
	Description        string     `json:"description"`
	SharedRequirements []Rule     `json:"shared_requirements"`
	SessionChecks      []string   `json:"session_checks"`
}

type PlanScopeReader func(context.Context, PlanSelector) (PlanScope, error)

func GetPlanScope(ctx context.Context, endpoint, credential string, selector PlanSelector) (PlanScope, error) {
	if !selector.valid() {
		return PlanScope{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "plan.show", selector)
	if err != nil {
		return PlanScope{}, err
	}
	var result PlanScope
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !selector.matches(result.PlanRevision) || !result.validScope(selector, object(raw)) {
		return PlanScope{}, ErrProtocol
	}
	return result, nil
}

func (result PlanScope) validScope(selector PlanSelector, fields map[string]json.RawMessage) bool {
	if !requiredValues(fields, "description", "shared_requirements", "session_checks") || strings.TrimSpace(result.Goal) == "" || !safePlanText(result.Goal) || !safePlanText(result.Description) {
		return false
	}
	if selector.Revision == nil && (result.ActiveRevision != 0 || result.Approval == "discarded") || result.Approval == "approved" && result.ActiveRevision != 0 {
		return false
	}
	if draft := result.Draft; draft != nil {
		if !draft.validQuestionState() || selector.Revision != nil || result.Approval != "approved" || draft.Revision <= result.Revision || draft.Approval != "pending" && draft.Approval != "rejected" || draft.Reason != "" || object(fields["draft"])["reason"] != nil || (draft.QuestionState == "" && object(fields["draft"])["question_state"] != nil) {
			return false
		}
	} else if fields["draft"] != nil {
		return false
	}
	seen := map[int64]bool{}
	for _, rule := range result.SharedRequirements {
		if rule.ID <= 0 || seen[rule.ID] || ValidateMarkdown(rule.Text) != nil {
			return false
		}
		seen[rule.ID] = true
	}
	return validCheckNames(result.SessionChecks) && validQuestions(result.Questions) && answersMatch(result.Questions, result.Answers) && (result.Approval != "approved" || len(result.Questions) == 0)
}

func planShow(ctx context.Context, fields map[string]json.RawMessage, read PlanScopeReader) (json.RawMessage, *Error) {
	selector, rejection := parsePlanSelector(fields)
	if rejection != nil {
		return nil, rejection
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := read(ctx, selector)
	if err != nil {
		return planResult(nil, err)
	}
	return planResult(json.Marshal(result))
}
