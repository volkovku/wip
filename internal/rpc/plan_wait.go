package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"uuid"
)

type PlanWaitResult struct {
	SessionID string   `json:"session_id"`
	Revision  int64    `json:"revision"`
	Decision  string   `json:"decision"`
	Answers   []Answer `json:"answers,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

type PlanWaiter func(context.Context, PlanSelector) (PlanWaitResult, error)

func WaitPlan(ctx context.Context, endpoint, credential string, selector PlanSelector) (PlanWaitResult, error) {
	id, err := uuid.Parse(selector.SessionID)
	if err != nil || selector.Revision == nil || *selector.Revision <= 0 {
		return PlanWaitResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "plan.wait", selector)
	if err != nil {
		return PlanWaitResult{}, err
	}
	var result PlanWaitResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != id.String() || result.Revision != *selector.Revision {
		return PlanWaitResult{}, ErrProtocol
	}
	if result.Decision != "answered" && result.Answers != nil {
		return PlanWaitResult{}, ErrProtocol
	}
	switch result.Decision {
	case "answered":
		if result.Reason != "" || selector.Answers && !validAnswers(result.Answers) || !selector.Answers && result.Answers != nil {
			return PlanWaitResult{}, ErrProtocol
		}
	case "approved", "discarded", "superseded":
		if selector.Answers && result.Decision == "approved" {
			return PlanWaitResult{}, ErrProtocol
		}
		if result.Reason != "" {
			return PlanWaitResult{}, ErrProtocol
		}
	case "rejected":
		if ValidateReason(result.Reason) != nil {
			return PlanWaitResult{}, ErrProtocol
		}
	default:
		return PlanWaitResult{}, ErrProtocol
	}
	return result, nil
}

func planWait(ctx context.Context, fields map[string]json.RawMessage, wait PlanWaiter) (json.RawMessage, *Error) {
	var answers bool
	if raw, ok := fields["answers"]; ok {
		if jsonv2.Unmarshal(raw, &answers) != nil || !answers {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
		delete(fields, "answers")
	}
	selector, rejection := parsePlanSelector(fields)
	selector.Answers = answers
	if rejection != nil || selector.Revision == nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if wait == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := wait(ctx, selector)
	if err != nil {
		return planResult(nil, err)
	}
	return planResult(json.Marshal(result))
}
