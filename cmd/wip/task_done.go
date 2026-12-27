package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskDone(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.CompleteTask(ctx, taskChange(op))
	return writeTaskUpdate(op, result, err, "completed")
}
