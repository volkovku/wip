package main

import (
	"context"
	"fmt"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func commentAdd(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.AddComment(ctx, rpc.NoteParams{SessionID: op.SessionID, TaskID: op.TaskID, Actor: op.Actor, Text: op.Text})
	return writeNote(op, result, err)
}

func writeNote(op cli.Operation, result rpc.NoteResult, err error) error {
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("%d\n", result.EventID))
}
