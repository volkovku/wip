package main

import (
	"context"
	"fmt"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskBlock(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.BlockTask(ctx, taskChange(op))
	return writeTaskUpdate(op, result, err, "blocked")
}
func taskChange(op cli.Operation) rpc.TaskChange {
	return rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: op.SessionID, TaskID: *op.TaskID, Actor: op.Actor, IfVersion: op.IfVersion}, Reason: op.Reason}
}
func writeTaskUpdate(op cli.Operation, result rpc.TaskUpdate, err error, label string) error {
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("Task #%d %s · version %d\n", result.TaskID, label, result.Version))
}
