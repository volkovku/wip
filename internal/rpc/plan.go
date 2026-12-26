package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"uuid"
)

type PlanSelector struct {
	SessionID string `json:"session_id"`
	Revision  *int64 `json:"revision,omitempty"`
}
type PlanReader func(context.Context, PlanSelector) (PlanRevision, string, string, error)

var ErrPlanNotFound = errors.New("no plan")
var ErrRevisionNotFound = errors.New("revision not found")

func (selector PlanSelector) valid() bool {
	_, err := uuid.Parse(selector.SessionID)
	return err == nil && (selector.Revision == nil || *selector.Revision > 0)
}

func (selector PlanSelector) matches(result PlanRevision) bool {
	id, err := uuid.Parse(selector.SessionID)
	return err == nil && result.valid(id.String()) && (selector.Revision == nil || *selector.Revision == result.Revision)
}

func readPlan(ctx context.Context, fields map[string]json.RawMessage, read PlanReader) (PlanRevision, string, string, *Error) {
	var selector PlanSelector
	if len(fields) < 1 || len(fields) > 2 || !nonblank(fields["session_id"], &selector.SessionID) || len(fields) == 2 && (jsonv2.Unmarshal(fields["revision"], &selector.Revision) != nil || selector.Revision == nil) || !selector.valid() {
		return PlanRevision{}, "", "", &Error{CodeInvalidParams, "Invalid params"}
	}
	if read == nil {
		return PlanRevision{}, "", "", &Error{CodeMethodNotFound, "Method not found"}
	}
	id, _ := uuid.Parse(selector.SessionID)
	selector.SessionID = id.String()
	revision, markdown, html, err := read(ctx, selector)
	_, rejection := planResult(nil, err)
	return revision, markdown, html, rejection
}
