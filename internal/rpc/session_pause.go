package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
)

func PauseSession(ctx context.Context, endpoint, credential string, params SessionChange) (SessionUpdate, error) {
	return changeSession(ctx, endpoint, credential, "session.pause", "paused", params)
}

func sessionPause(ctx context.Context, fields map[string]json.RawMessage, write SessionWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	var reason string
	if raw, ok := fields["reason"]; ok {
		if jsonv2.Unmarshal(raw, &reason) != nil || ValidateReason(reason) != nil {
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
		delete(fields, "reason")
	}
	return sessionChange(ctx, fields, write, started, id, invocation, reason)
}
