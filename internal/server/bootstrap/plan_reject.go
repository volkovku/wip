package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func RejectPlan(ctx context.Context, params rpc.PlanDecisionParams) (rpc.PlanRevision, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanRevision{}, err
	}
	return rpc.RejectPlan(ctx, current.Endpoint, current.Credential, params)
}
