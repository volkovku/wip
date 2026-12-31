package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func AddUsage(ctx context.Context, params rpc.UsageParams) (rpc.UsageReceipt, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.UsageReceipt{}, err
	}
	return rpc.AddUsage(ctx, current.Endpoint, current.Credential, params)
}
