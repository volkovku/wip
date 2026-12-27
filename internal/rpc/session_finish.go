package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func FinishSession(ctx context.Context, endpoint, credential, session string) (SessionUpdate, error) {
	return changeSession(ctx, endpoint, credential, "session.finish", "finished", SessionChange{SessionID: session})
}

func sessionFinish(ctx context.Context, fields map[string]json.RawMessage, write SessionWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	if len(fields) != 1 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	return sessionChange(ctx, fields, write, started, id, invocation, "")
}
