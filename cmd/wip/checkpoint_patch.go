package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/volkovku/wip/internal/server/bootstrap"
	"io"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
)

func checkpointPatch(ctx context.Context, op cli.Operation) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20+1))
	if err != nil {
		return localInputError{err}
	}
	patch, err := rpc.ParseCheckpointPatch(raw)
	if err != nil {
		return localInputError{errors.New("invalid checkpoint patch")}
	}
	result, err := bootstrap.PatchCheckpoint(ctx, rpc.CheckpointPatchParams{SessionID: op.SessionID, Report: patch})
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("Checkpoint #%d saved\n", result.EventID))
}
