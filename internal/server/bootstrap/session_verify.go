package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func VerifySession(ctx context.Context, params rpc.CheckParams) (rpc.CheckResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.CheckResult{}, err
	}
	return rpc.VerifySession(ctx, current.Endpoint, current.Credential, params)
}
