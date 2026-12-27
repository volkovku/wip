package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"
	"unicode"
	"uuid"
)

var ErrStaleRevision = errors.New("superseded revision. Run wip plan-preview for the latest revision")

type PlanDecisionParams struct {
	SessionID string `json:"session_id"`
	Revision  int64  `json:"revision"`
	Reason    string `json:"reason,omitempty"`
	Actor     string `json:"actor,omitempty"`
}

type PlanDecider func(context.Context, PlanDecisionParams, time.Time, json.RawMessage) (json.RawMessage, error)

func decidePlan(ctx context.Context, endpoint, credential, method, approval string, params PlanDecisionParams) (PlanRevision, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.Revision <= 0 || params.Actor != "" && !ValidActor(params.Actor) || approval == "approved" && params.Reason != "" || approval == "rejected" && ValidateReason(params.Reason) != nil {
		return PlanRevision{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, method, params)
	if err != nil {
		return PlanRevision{}, err
	}
	var result PlanRevision
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(session.String()) || result.Revision != params.Revision || result.Approval != approval {
		return PlanRevision{}, ErrProtocol
	}
	return result, nil
}

func planDecision(ctx context.Context, fields map[string]json.RawMessage, decide PlanDecider, started time.Time, id json.RawMessage, reject bool) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	var params PlanDecisionParams
	if !nonblank(fields["session_id"], &params.SessionID) || jsonv2.Unmarshal(fields["revision"], &params.Revision) != nil || params.Revision <= 0 {
		return nil, invalid
	}
	session, err := uuid.Parse(params.SessionID)
	if err != nil {
		return nil, invalid
	}
	params.SessionID = session.String()
	expected := 2
	if reject {
		expected++
		if jsonv2.Unmarshal(fields["reason"], &params.Reason) != nil || ValidateReason(params.Reason) != nil {
			return nil, invalid
		}
	}
	params.Actor = "owner"
	if raw, ok := fields["actor"]; ok {
		expected++
		if jsonv2.Unmarshal(raw, &params.Actor) != nil || !ValidActor(params.Actor) {
			return nil, invalid
		}
	}
	if len(fields) != expected {
		return nil, invalid
	}
	if decide == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return planResult(decide(ctx, params, started, id))
}

func ValidateReason(reason string) error { return validatePlanText(reason, "reason") }

func ValidActor(actor string) bool {
	if !ValidStepName(actor) {
		return false
	}
	for _, r := range actor {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}
