package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func DraftPlan(ctx context.Context, session string) (rpc.PlanRevision, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanRevision{}, err
	}
	return rpc.DraftPlan(ctx, current.Endpoint, current.Credential, session)
}
