package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
)

func checkList(ctx context.Context, op cli.Operation) error {
	return writeList(ctx, op)
}
