package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func HandoffTask(ctx context.Context, params rpc.TaskChange) (rpc.TaskUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskUpdate{}, err
	}
	return rpc.HandoffTask(ctx, current.Endpoint, current.Credential, params)
}
