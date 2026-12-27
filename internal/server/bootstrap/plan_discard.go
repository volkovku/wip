package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func DiscardPlan(ctx context.Context, params rpc.PlanDecisionParams) (rpc.PlanRevision, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanRevision{}, err
	}
	return rpc.DiscardPlan(ctx, current.Endpoint, current.Credential, params)
}
