package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func ResumeSession(ctx context.Context, endpoint, credential string, params SessionChange) (SessionUpdate, error) {
	return changeSession(ctx, endpoint, credential, "session.resume", "open", params)
}

func sessionResume(ctx context.Context, fields map[string]json.RawMessage, write SessionWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	var reason string
	return sessionChange(ctx, fields, write, started, id, invocation, reason)
}
