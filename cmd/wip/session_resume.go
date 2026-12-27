package main

import (
	"context"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionResume(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ResumeSession(ctx, rpc.SessionChange{SessionID: op.SessionID, Actor: op.Actor, Reason: op.Reason})
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, "Session resumed\n")
}
