package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func SubmitTaskReview(ctx context.Context, params rpc.ReviewActivityParams) (rpc.ReviewActivityResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.ReviewActivityResult{}, err
	}
	return rpc.SubmitTaskReview(ctx, current.Endpoint, current.Credential, params)
}
