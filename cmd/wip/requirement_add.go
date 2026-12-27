package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func requirementAdd(ctx context.Context, op cli.Operation) error {
	return writeEdit(ctx, op)
}
