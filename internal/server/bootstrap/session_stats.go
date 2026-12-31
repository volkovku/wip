package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStats(ctx context.Context, params rpc.StatsParams) (rpc.SessionStats, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionStats{}, err
	}
	return rpc.GetSessionStats(ctx, current.Endpoint, current.Credential, params)
}
