package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStatus(ctx context.Context, selector string) (rpc.SessionStatus, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionStatus{}, err
	}
	return rpc.GetSessionStatus(ctx, current.Endpoint, current.Credential, selector)
}
