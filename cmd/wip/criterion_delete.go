package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func criterionDelete(ctx context.Context, op cli.Operation) error {
	return writeEdit(ctx, op)
}
