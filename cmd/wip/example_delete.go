package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func exampleDelete(ctx context.Context, op cli.Operation) error {
	return writeEdit(ctx, op)
}
