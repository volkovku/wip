package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func usageSummary(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.UsageSummary(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, cli.UsageText(result.Usage))
}
