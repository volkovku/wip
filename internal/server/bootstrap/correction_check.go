package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func CheckCorrection(ctx context.Context, params rpc.ReviewActivityParams) (rpc.ReviewActivityResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.ReviewActivityResult{}, err
	}
	return rpc.CheckCorrection(ctx, current.Endpoint, current.Credential, params)
}
