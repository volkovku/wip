package main

import (
	"context"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

type localInputError struct{ error }

// Keep the original CLI diagnostic if the server is unavailable.
func reportRejection(op cli.Operation, started time.Time) {
	if op.Edit.TaskID > 0 {
		op.TaskID = &op.Edit.TaskID
	}
	report := rpc.ClientRejection{SessionID: op.SessionID, Command: op.Command, TaskID: op.TaskID, StartedAt: started.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), DurationMS: time.Since(started).Milliseconds(), ErrorCode: rpc.CodeInvalidParams, Retrospective: op.Commands || op.Command == "session-stats"}
	if op.StepID > 0 {
		report.StepID = &op.StepID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = bootstrap.ReportRejection(ctx, report)
}
