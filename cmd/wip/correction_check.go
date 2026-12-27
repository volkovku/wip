package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func checkCorrection(ctx context.Context, op cli.Operation) error {
	params, err := activityParams(op)
	if err != nil {
		return localInputError{err}
	}
	result, err := bootstrap.CheckCorrection(ctx, params)
	return writeActivity(op, result, err)
}
