package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func ReviewSession(ctx context.Context, params rpc.ReviewParams) (rpc.ReviewResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.ReviewResult{}, err
	}
	return rpc.ReviewSession(ctx, current.Endpoint, current.Credential, params)
}
