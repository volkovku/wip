package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func EditPlan(ctx context.Context, method string, params rpc.PlanEdit) (rpc.EditResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.EditResult{}, err
	}
	return rpc.EditPlan(ctx, current.Endpoint, current.Credential, method, params)
}
