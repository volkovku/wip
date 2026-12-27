package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func checkpointSet(ctx context.Context, op cli.Operation) error {
	if op.Stdin {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20+1))
		if err != nil {
			return localInputError{err}
		}
		op.Checkpoint, err = rpc.ParseCheckpoint(raw)
		if err != nil {
			return localInputError{errors.New("invalid checkpoint report")}
		}
	}
	result, err := bootstrap.SetCheckpoint(ctx, rpc.CheckpointParams{SessionID: op.SessionID, Report: op.Checkpoint})
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("Checkpoint #%d saved\n", result.EventID))
}
