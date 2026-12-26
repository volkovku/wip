package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ImportPlan(ctx context.Context, params rpc.PlanImportParams) (rpc.PlanRevision, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanRevision{}, err
	}
	return rpc.ImportPlan(ctx, current.Endpoint, current.Credential, params)
}
