package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
	"uuid"
)

type PlanDrafter func(context.Context, string, time.Time, json.RawMessage) (json.RawMessage, error)

func DraftPlan(ctx context.Context, endpoint, credential, session string) (PlanRevision, error) {
	id, err := uuid.Parse(session)
	if err != nil {
		return PlanRevision{}, err
	}
	raw, err := call(ctx, endpoint, credential, "plan.draft", PlanSelector{SessionID: session})
	if err != nil {
		return PlanRevision{}, err
	}
	var result PlanRevision
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !result.valid(id.String()) || result.Approval != "pending" || result.ActiveRevision == 0 {
		return PlanRevision{}, ErrProtocol
	}
	return result, nil
}

func planDraft(ctx context.Context, fields map[string]json.RawMessage, draft PlanDrafter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	if len(fields) != 1 || session == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if draft == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return planResult(draft(ctx, session, started, id))
}
