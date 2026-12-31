package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func UsageSummary(ctx context.Context, session string) (rpc.UsageResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.UsageResult{}, err
	}
	return rpc.GetUsageSummary(ctx, current.Endpoint, current.Credential, session)
}
