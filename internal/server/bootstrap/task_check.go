package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func CheckTask(ctx context.Context, params rpc.CheckParams) (rpc.CheckResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckResult{}, err
	}
	return rpc.CheckTask(ctx, current.Endpoint, current.Credential, params)
}
