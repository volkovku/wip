package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func dependencyRemove(ctx context.Context, op cli.Operation) error {
	return writeEdit(ctx, op)
}
