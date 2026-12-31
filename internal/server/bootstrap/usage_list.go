package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func UsageList(ctx context.Context, selector rpc.UsageSelector) (rpc.UsagePage, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.UsagePage{}, err
	}
	return rpc.ListUsage(ctx, current.Endpoint, current.Credential, selector)
}
