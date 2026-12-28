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

func sessionReview(ctx context.Context, op cli.Operation) error {
	if op.Stdin {
		const limit = 8 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit+1))
		if err != nil {
			return localInputError{err}
		}
		if len(raw) > limit {
			return localInputError{errors.New("report exceeds 8 MiB")}
		}
		op.Review, err = rpc.ParseReview(raw)
		if err != nil {
			return localInputError{errors.New("invalid review report")}
		}
	}
	if op.Delivery != "" {
		if op.Review.Delivery != "" {
			return localInputError{errors.New("supply the destination once")}
		}
		op.Review.Delivery = op.Delivery
	}
	result, err := bootstrap.ReviewSession(ctx, rpc.ReviewParams{SessionID: op.SessionID, Report: op.Review})
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("Review · revision %d · %s · %s\n", result.Revision, cli.TerminalText(result.Reporter), result.Decision))
}
