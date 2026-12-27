package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskUnblock(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.UnblockTask(ctx, taskChange(op))
	return writeTaskUpdate(op, result, err, "unblocked")
}
