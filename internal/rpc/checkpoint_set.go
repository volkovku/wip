package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func SetCheckpoint(ctx context.Context, endpoint, credential string, params CheckpointParams) (CheckpointResult, error) {
	raw, err := call(ctx, endpoint, credential, "checkpoint.set", params)
	if err != nil {
		return CheckpointResult{}, err
	}
	return decodeCheckpoint(raw, params.SessionID)
}
func checkpointSet(ctx context.Context, fields map[string]json.RawMessage, write CheckpointWriter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	report, err := ParseCheckpoint(fields["report"])
	if session == "" || len(fields) != 2 || err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, CheckpointParams{SessionID: session, Report: report}, started, id))
}
