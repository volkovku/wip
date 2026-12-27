package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func dependencyList(ctx context.Context, op cli.Operation) error {
	return writeList(ctx, op)
}
