package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func AddCorrections(ctx context.Context, params rpc.ReviewActivityParams) (rpc.ReviewActivityResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.ReviewActivityResult{}, err
	}
	return rpc.AddCorrections(ctx, current.Endpoint, current.Credential, params)
}
