package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionContext(ctx context.Context, selector string, task *int64) (rpc.SessionContext, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionContext{}, err
	}
	return rpc.GetSessionContext(ctx, current.Endpoint, current.Credential, selector, task)
}
