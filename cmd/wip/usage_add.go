package main

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func usageAdd(ctx context.Context, op cli.Operation) error {
	if op.Stdin {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, rpc.MaxUsageBytes+1))
		if err != nil {
			return localInputError{err}
		}
		op.Usage, err = rpc.ParseUsage(raw)
		if err != nil {
			return localInputError{errors.New("invalid usage report (maximum 4096 bytes)")}
		}
	}
	result, err := bootstrap.AddUsage(ctx, rpc.UsageParams{SessionID: op.SessionID, Report: op.Usage})
	if err != nil {
		var rejected *rpc.Error
		if errors.As(err, &rejected) && (rejected.Code == rpc.CodeUsageConflict || rejected.Code == rpc.CodeUsageLimit) {
			return errors.New(rejected.Message)
		}
		return planError(err)
	}
	text := "Reported usage saved\n"
	if result.Replayed {
		text = "Reported usage already saved\n"
	}
	return writePlan(op.JSON, result, text)
}
