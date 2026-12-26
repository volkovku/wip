package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func StartStep(ctx context.Context, params rpc.StepStartParams) (rpc.StepStartResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.StepStartResult{}, err
	}
	return rpc.StartStep(ctx, current.Endpoint, current.Credential, params)
}
