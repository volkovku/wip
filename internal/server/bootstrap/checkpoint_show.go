package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func ShowCheckpoint(ctx context.Context, session string) (rpc.CheckpointResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckpointResult{}, err
	}
	return rpc.ShowCheckpoint(ctx, current.Endpoint, current.Credential, session)
}
