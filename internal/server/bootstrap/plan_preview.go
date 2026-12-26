package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func PreviewPlan(ctx context.Context, params rpc.PlanSelector) (rpc.PlanPreviewResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanPreviewResult{}, err
	}
	return rpc.PreviewPlan(ctx, current.Endpoint, current.Credential, params)
}
