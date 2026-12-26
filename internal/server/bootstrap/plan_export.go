package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ExportPlan(ctx context.Context, params rpc.PlanSelector) (rpc.PlanExportResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanExportResult{}, err
	}
	return rpc.ExportPlan(ctx, current.Endpoint, current.Credential, params)
}
