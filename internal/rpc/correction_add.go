package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"
)

func ParseCorrectionBatch(raw []byte) (CorrectionBatch, error) {
	var batch CorrectionBatch
	if jsonv2.Unmarshal(raw, &batch, jsonv2.RejectUnknownMembers(true)) != nil || !ValidActor(batch.Reporter) || batch.Revision <= 0 || batch.ReviewID <= 0 || len(batch.Corrections) == 0 {
		return CorrectionBatch{}, ErrProtocol
	}
	for _, item := range batch.Corrections {
		if !item.valid() {
			return CorrectionBatch{}, ErrProtocol
		}
	}
	return batch, nil
}

func AddCorrections(ctx context.Context, endpoint, credential string, params ReviewActivityParams) (ReviewActivityResult, error) {
	report, err := ParseCorrectionBatch(params.Report)
	if err != nil || params.TaskID != nil {
		return ReviewActivityResult{}, ErrProtocol
	}
	return submitActivity(ctx, endpoint, credential, "correction.add", params, report.Revision)
}

func addCorrections(ctx context.Context, fields map[string]json.RawMessage, write ReviewActivityWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	if _, err := ParseCorrectionBatch(fields["report"]); err != nil || len(fields) != 2 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	return writeActivity(ctx, fields, write, started, id, invocation)
}
