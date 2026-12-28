package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func PlanScope(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanScope, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanScope{}, err
	}
	return rpc.GetPlanScope(ctx, current.Endpoint, current.Credential, selector)
}
