package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func SetCheckpoint(ctx context.Context, params rpc.CheckpointParams) (rpc.CheckpointResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckpointResult{}, err
	}
	return rpc.SetCheckpoint(ctx, current.Endpoint, current.Credential, params)
}
