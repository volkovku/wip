package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func addCorrections(ctx context.Context, op cli.Operation) error {
	params, err := activityParams(op)
	if err != nil {
		return localInputError{err}
	}
	result, err := bootstrap.AddCorrections(ctx, params)
	return writeActivity(op, result, err)
}
