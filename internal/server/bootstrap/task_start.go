package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func StartTask(ctx context.Context, params rpc.TaskStartParams) (rpc.StepStartResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.StepStartResult{}, err
	}
	return rpc.StartTask(ctx, current.Endpoint, current.Credential, params)
}
