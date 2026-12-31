package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func PatchCheckpoint(ctx context.Context, params rpc.CheckpointPatchParams) (rpc.CheckpointConfirmation, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckpointConfirmation{}, err
	}
	return rpc.PatchCheckpoint(ctx, current.Endpoint, current.Credential, params)
}
