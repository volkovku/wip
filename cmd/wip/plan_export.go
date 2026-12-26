package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planExport(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ExportPlan(ctx, rpc.PlanSelector{SessionID: op.SessionID, Revision: op.Revision})
	if err != nil {
		return planError(err)
	}
	return writePlan(op.JSON, result, result.Markdown)
}
