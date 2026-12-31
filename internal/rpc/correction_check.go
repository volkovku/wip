package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func ParseCorrectionCheck(raw []byte) (CorrectionCheck, error) {
	fields := object(raw)
	review, finding := positiveID(fields["review_id"]), positiveID(fields["finding"])
	if review == nil || finding == nil {
		return CorrectionCheck{}, ErrProtocol
	}
	delete(fields, "review_id")
	delete(fields, "finding")
	check, err := json.Marshal(fields)
	if err != nil {
		return CorrectionCheck{}, ErrProtocol
	}
	report, err := ParseCheck(check)
	if err != nil || report.CriterionID != 0 || report.TestingStepID != 0 || report.Outcome == "invalidated" || report.SourceRevision == nil || report.SourceDigest == nil || validatePlanText(*report.SourceRevision, "source_revision") != nil || validatePlanText(*report.SourceDigest, "source_digest") != nil {
		return CorrectionCheck{}, ErrProtocol
	}
	return CorrectionCheck{CheckReport: report, ReviewID: *review, Finding: *finding}, nil
}

func CheckCorrection(ctx context.Context, endpoint, credential string, params ReviewActivityParams) (ReviewActivityResult, error) {
	report, err := ParseCorrectionCheck(params.Report)
	if err != nil || params.TaskID != nil {
		return ReviewActivityResult{}, ErrProtocol
	}
	return submitActivity(ctx, endpoint, credential, "correction.check", params, report.Revision)
}

func checkCorrection(ctx context.Context, fields map[string]json.RawMessage, write ReviewActivityWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	if _, err := ParseCorrectionCheck(fields["report"]); err != nil || len(fields) != 2 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	return writeActivity(ctx, fields, write, started, id, invocation)
}
