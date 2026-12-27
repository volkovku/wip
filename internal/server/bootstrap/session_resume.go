package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func ResumeSession(ctx context.Context, params rpc.SessionChange) (rpc.SessionUpdate, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionUpdate{}, err
	}
	return rpc.ResumeSession(ctx, current.Endpoint, current.Credential, params)
}
