package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func taskMove(ctx context.Context, op cli.Operation) error {
	return writeEdit(ctx, op)
}
