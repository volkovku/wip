package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"strings"
	"uuid"
)

type PlanList struct {
	Scope        string        `json:"scope,omitempty"`
	Checks       *[]string     `json:"checks,omitempty"`
	Examples     *[]Rule       `json:"examples,omitempty"`
	Criteria     *[]ScopedRule `json:"criteria,omitempty"`
	Requirements *[]ScopedRule `json:"requirements,omitempty"`
	PlanRevision
	TaskID        int64           `json:"task_id,omitempty"`
	Prerequisites *[]Prerequisite `json:"prerequisites,omitempty"`
}

type Prerequisite struct {
	TaskID int64  `json:"task_id"`
	Status string `json:"status"`
}

type PlanLister func(context.Context, string, PlanEdit) (PlanList, error)

func ListPlan(ctx context.Context, endpoint, credential, method string, params PlanEdit) (PlanList, error) {
	if err := params.Validate(method); err != nil {
		return PlanList{}, err
	}
	session, _ := uuid.Parse(params.SessionID)
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return PlanList{}, err
	}
	var result PlanList
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(session.String()) || result.TaskID != params.TaskID || !result.matches(method) {
		return PlanList{}, ErrProtocol
	}
	return result, nil
}

func (result PlanList) matches(method string) bool {
	if method == "check.list" {
		if result.Examples != nil || result.Checks == nil || result.Criteria != nil || result.Requirements != nil || result.Prerequisites != nil {
			return false
		}
		if result.TaskID == 0 && result.Scope != "session" || result.TaskID > 0 && result.Scope != "task" {
			return false
		}
		return validCheckNames(*result.Checks)
	}
	if result.Scope != "" || result.Checks != nil {
		return false
	}
	if method == "example.list" {
		if result.Examples == nil || result.Prerequisites != nil || result.Criteria != nil || result.Requirements != nil {
			return false
		}
		seen := map[int64]bool{}
		for _, example := range *result.Examples {
			if example.ID <= 0 || seen[example.ID] || ValidateMarkdown(example.Text) != nil {
				return false
			}
			seen[example.ID] = true
		}
		return true
	}
	if result.Examples != nil {
		return false
	}
	if method == "criterion.list" || method == "requirement.list" {
		rules := result.Requirements
		if method == "criterion.list" {
			rules = result.Criteria
		}
		if result.Prerequisites != nil || rules == nil || result.Criteria != nil && result.Requirements != nil {
			return false
		}
		seen := map[int64]bool{}
		for _, rule := range *rules {
			if method == "criterion.list" && rule.TaskID != result.TaskID || rule.ID <= 0 || seen[rule.ID] || rule.TaskID < 0 || result.TaskID != 0 && rule.TaskID != 0 && result.TaskID != rule.TaskID || ValidateMarkdown(rule.Text) != nil {
				return false
			}
			seen[rule.ID] = true
		}
		return true
	}
	if result.Criteria != nil || result.Requirements != nil || result.Prerequisites == nil {
		return false
	}
	var last int64
	for _, item := range *result.Prerequisites {
		if item.TaskID <= last || item.TaskID == result.TaskID {
			return false
		}
		switch item.Status {
		case "open", "active", "closed", "blocked":
		default:
			return false
		}
		last = item.TaskID
	}
	return true
}

func planList(ctx context.Context, method string, fields map[string]json.RawMessage, read PlanLister) (json.RawMessage, *Error) {
	p := PlanEdit{SessionID: querySessionID(fields)}
	if task := queryTaskID(fields); task != nil {
		p.TaskID = *task
	}
	if len(fields) != 1 && (len(fields) != 2 || p.TaskID == 0) || p.Validate(method) != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(read(ctx, method, p))
}

type ScopedRule struct {
	Rule
	TaskID int64 `json:"task_id,omitempty"`
}

func validCheckNames(names []string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if !safePlanText(name) || name == "" || name != strings.Join(strings.Fields(name), " ") || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}
