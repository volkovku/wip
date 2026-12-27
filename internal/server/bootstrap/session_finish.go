package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func FinishSession(ctx context.Context, session string) (rpc.SessionUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionUpdate{}, err
	}
	return rpc.FinishSession(ctx, current.Endpoint, current.Credential, session)
}
