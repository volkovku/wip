package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	jsonv2 "encoding/json/v2"
)

type StepFinishParams struct {
	SessionID string `json:"session_id"`
	StepID    int64  `json:"step_id"`
	Outcome   string `json:"outcome"`
}

type StepFinishResult struct {
	StepIdentity
	FinishedAt     string `json:"finished_at"`
	Outcome        string `json:"outcome"`
	FinishObserved bool   `json:"finish_observed"`
}

type StepFinisher func(context.Context, StepFinishParams, time.Time, json.RawMessage) (json.RawMessage, error)

var ErrStepNotFound = errors.New("step not found")
var ErrStepFinished = errors.New("step already finished")

func FinishStep(ctx context.Context, endpoint, credential string, params StepFinishParams) (StepFinishResult, error) {
	id, err := uuid.Parse(params.SessionID)
	if err != nil || params.StepID <= 0 || !ValidOutcome(params.Outcome) {
		return StepFinishResult{}, errors.New("invalid step parameters")
	}
	raw, err := call(ctx, endpoint, credential, "step.finish", params)
	if err != nil {
		return StepFinishResult{}, err
	}
	var result StepFinishResult
	fields := object(raw)
	if len(fields) != 7 || string(fields["finish_observed"]) == "null" || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil ||
		!result.valid(id.String()) || result.StepID != params.StepID || result.Outcome != params.Outcome || result.FinishObserved != (params.Outcome == "interrupted") {
		return StepFinishResult{}, ErrProtocol
	}
	if _, ok := parseStamp(result.FinishedAt); !ok {
		return StepFinishResult{}, ErrProtocol
	}
	return result, nil
}

func ValidOutcome(value string) bool {
	switch value {
	case "failed", "succeeded", "cancelled", "interrupted":
		return true
	default:
		return false
	}
}

func stepFinish(ctx context.Context, fields map[string]json.RawMessage, finish StepFinisher, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	var params StepFinishParams
	if len(fields) != 3 || jsonv2.Unmarshal(fields["session_id"], &params.SessionID) != nil ||
		jsonv2.Unmarshal(fields["step_id"], &params.StepID) != nil || params.StepID <= 0 ||
		jsonv2.Unmarshal(fields["outcome"], &params.Outcome) != nil || !ValidOutcome(params.Outcome) {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	selector, err := uuid.Parse(params.SessionID)
	if err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	params.SessionID = selector.String()
	if finish == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(finish(ctx, params, started, id))
}
