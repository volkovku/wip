package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func CompleteTask(ctx context.Context, params rpc.TaskChange) (rpc.TaskUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskUpdate{}, err
	}
	return rpc.CompleteTask(ctx, current.Endpoint, current.Credential, params)
}
