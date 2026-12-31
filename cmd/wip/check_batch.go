package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
	"io"
	"os"
	"strings"
)

func checkBatch(ctx context.Context, op cli.Operation) error {
	if (op.TaskID == nil) != (op.IfVersion == nil) {
		return localInputError{errors.New("use --task-id and --if-version together")}
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, rpc.CheckBatchLimit+1))
	if err != nil {
		return localInputError{err}
	}
	report, err := rpc.ParseCheckBatch(raw)
	if err != nil {
		return localInputError{err}
	}
	if op.TaskID != nil && report.TestingStepID != 0 {
		return localInputError{errTaskTestingStep}
	}
	result, err := bootstrap.SubmitCheckBatch(ctx, rpc.CheckBatchParams{SessionID: op.SessionID, TaskID: op.TaskID, IfVersion: op.IfVersion, Report: report})
	if err != nil {
		var rejection *rpc.Error
		if errors.As(err, &rejection) && (rejection.Code == rpc.CodeInvalidParams || rejection.Code == rpc.CodeBatchConflict) {
			return errors.New(cli.TerminalText(rejection.Message))
		}
		return stepError(err)
	}
	var text strings.Builder
	for _, item := range result.Items {
		fmt.Fprintf(&text, "Item %d · %s · event #%d", item.Position, item.Outcome, item.EventID)
		if item.StepID != nil {
			fmt.Fprintf(&text, " · step #%d", *item.StepID)
		}
		text.WriteByte('\n')
	}
	if result.Version != nil {
		fmt.Fprintf(&text, "Task #%d · version %d\n", *result.TaskID, *result.Version)
	}
	return writePlan(op.JSON, result, text.String())
}
