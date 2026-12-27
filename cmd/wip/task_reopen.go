package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskReopen(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ReopenTask(ctx, taskChange(op))
	return writeTaskUpdate(op, result, err, "reopened")
}
