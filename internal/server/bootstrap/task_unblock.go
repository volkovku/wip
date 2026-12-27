package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func UnblockTask(ctx context.Context, params rpc.TaskChange) (rpc.TaskUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskUpdate{}, err
	}
	return rpc.UnblockTask(ctx, current.Endpoint, current.Credential, params)
}
