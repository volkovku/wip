package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ListPlan(ctx context.Context, method string, params rpc.PlanEdit) (rpc.PlanList, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanList{}, err
	}
	return rpc.ListPlan(ctx, current.Endpoint, current.Credential, method, params)
}
