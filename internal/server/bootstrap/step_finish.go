package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func FinishStep(ctx context.Context, params rpc.StepFinishParams) (rpc.StepFinishResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.StepFinishResult{}, err
	}
	return rpc.FinishStep(ctx, current.Endpoint, current.Credential, params)
}
