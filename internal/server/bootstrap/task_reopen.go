package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ReopenTask(ctx context.Context, params rpc.TaskChange) (rpc.TaskUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskUpdate{}, err
	}
	return rpc.ReopenTask(ctx, current.Endpoint, current.Credential, params)
}
