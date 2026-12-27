package main

import (
	"context"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionFinish(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.FinishSession(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, "Session finished · "+result.FinishedAt+"\n")
}
