package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskStart(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.StartTask(ctx, rpc.TaskStartParams{SessionID: op.SessionID, TaskID: *op.TaskID, Actor: op.Actor, IfVersion: op.IfVersion})
	return writeStepStart(op.JSON, result, err)
}
