package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func History(ctx context.Context, params rpc.HistoryParams) (rpc.History, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.History{}, err
	}
	return rpc.GetHistory(ctx, current.Endpoint, current.Credential, params)
}
