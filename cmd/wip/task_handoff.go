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

func taskHandoff(ctx context.Context, op cli.Operation) error {
	if op.Stdin {
		const limit = 8 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit+1))
		if err != nil {
			return localInputError{err}
		}
		if len(raw) > limit {
			return localInputError{errors.New("report exceeds 8 MiB")}
		}
		op.Report, err = rpc.ParseHandoff(raw)
		if err != nil {
			return localInputError{errors.New("invalid handoff report")}
		}
	}
	params := taskChange(op)
	params.Report = op.Report
	result, err := bootstrap.HandoffTask(ctx, params)
	return writeTaskUpdate(op, result, err, "handoff saved")
}
