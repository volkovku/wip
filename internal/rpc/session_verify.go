package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func VerifySession(ctx context.Context, endpoint, credential string, params CheckParams) (CheckResult, error) {
	if params.Report.CriterionID != 0 || params.TaskID != nil || params.IfVersion != nil {
		return CheckResult{}, ErrProtocol
	}
	return sendCheck(ctx, endpoint, credential, "session.verify", params)
}

func sessionVerify(ctx context.Context, fields map[string]json.RawMessage, write CheckWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	report, err := ParseCheck(fields["report"])
	if err != nil || report.CriterionID != 0 || session == "" || len(fields) != 2 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, CheckParams{SessionID: session, Report: report, InvocationID: invocation}, started, id))
}
