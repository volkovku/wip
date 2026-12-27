package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func decisionAdd(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.AddDecision(ctx, rpc.NoteParams{SessionID: op.SessionID, TaskID: op.TaskID, Actor: op.Actor, Text: op.Text, Reason: op.Reason})
	return writeNote(op, result, err)
}
