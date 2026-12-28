package bootstrap

import (
	"context"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func WaitPlan(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanWaitResult, error) {
	discovery, cancel := context.WithTimeout(ctx, 10*time.Second)
	current, err := runningServer(discovery)
	cancel()
	if err != nil {
		return rpc.PlanWaitResult{}, err
	}
	return rpc.WaitPlan(ctx, current.Endpoint, current.Credential, selector)
}
