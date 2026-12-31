package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func SubmitCheckBatch(ctx context.Context, params rpc.CheckBatchParams) (rpc.CheckBatchResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckBatchResult{}, err
	}
	return rpc.SubmitCheckBatch(ctx, current.Endpoint, current.Credential, params)
}
