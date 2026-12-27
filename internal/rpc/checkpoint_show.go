package rpc

import (
	"context"
	"encoding/json"
)

func ShowCheckpoint(ctx context.Context, endpoint, credential, session string) (CheckpointResult, error) {
	raw, err := call(ctx, endpoint, credential, "checkpoint.show", struct {
		SessionID string `json:"session_id"`
	}{session})
	if err != nil {
		return CheckpointResult{}, err
	}
	return decodeCheckpoint(raw, session)
}
func checkpointShow(ctx context.Context, fields map[string]json.RawMessage, read CheckpointReader) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	if session == "" || len(fields) != 1 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return queryResult(read(ctx, session))
}
