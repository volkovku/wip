package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
)

func HandoffTask(ctx context.Context, endpoint, credential string, params TaskChange) (TaskUpdate, error) {
	if params.Report == nil || !params.Report.valid() || params.Reason != "" || params.Actor != "" {
		return TaskUpdate{}, ErrProtocol
	}
	return updateTask(ctx, endpoint, credential, "task.handoff", params)
}

func ParseHandoff(raw []byte) (*Handoff, error) {
	var report Handoff
	if jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil || !report.valid() {
		return nil, ErrProtocol
	}
	fields := object(raw)
	for _, key := range []string{"done", "remaining", "decisions", "uncertainties"} {
		var items []json.RawMessage
		if json.Unmarshal(fields[key], &items) != nil {
			return nil, ErrProtocol
		}
		for _, item := range items {
			if len(item) == 0 || item[0] != '"' {
				return nil, ErrProtocol
			}
		}
	}
	return &report, nil
}

func (h Handoff) valid() bool {
	if !ValidActor(h.Reporter) {
		return false
	}
	for _, items := range [][]string{h.Done, h.Remaining, h.Decisions, h.Uncertainties} {
		if items == nil {
			return false
		}
		for _, item := range items {
			if !safePlanText(item) {
				return false
			}
		}
	}
	return true
}

func taskHandoff(ctx context.Context, fields map[string]json.RawMessage, write TaskWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	report, err := ParseHandoff(fields["report"])
	if err != nil || fields["actor"] != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	delete(fields, "report")
	actor, err := json.Marshal(report.Reporter)
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not encode reporter"}
	}
	fields["actor"] = actor
	return taskChange(ctx, fields, write, started, id, invocation, TaskChange{Report: report})
}
