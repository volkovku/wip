package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func AddDecision(ctx context.Context, endpoint, credential string, params NoteParams) (NoteResult, error) {
	return callNote(ctx, endpoint, credential, "decision.add", params)
}
func decisionAdd(ctx context.Context, fields map[string]json.RawMessage, write NoteWriter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	return addNote(ctx, fields, write, started, id, true)
}
