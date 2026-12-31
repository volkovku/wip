package rpc

import (
	"context"
	"encoding/json"
	"time"
)

func CheckTask(ctx context.Context, endpoint, credential string, params CheckParams) (CheckResult, error) {
	if params.TaskID == nil || params.Report.TestingStepID != 0 {
		return CheckResult{}, ErrProtocol
	}
	return sendCheck(ctx, endpoint, credential, "task.check", params)
}

func taskCheck(ctx context.Context, fields map[string]json.RawMessage, write CheckWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	report, err := ParseCheck(fields["report"])
	if err != nil || fields["actor"] != nil || report.TestingStepID != 0 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	delete(fields, "report")
	params, ok := taskParams(fields, invocation)
	if !ok {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := write(ctx, CheckParams{SessionID: params.SessionID, TaskID: &params.TaskID, IfVersion: params.IfVersion, Report: report, InvocationID: invocation}, started, id)
	return taskWriteResult(params, result, err)
}
