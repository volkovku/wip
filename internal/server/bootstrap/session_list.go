package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func ListSessions(ctx context.Context, project string) ([]rpc.SessionSummary, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return nil, err
	}
	return rpc.ListSessions(ctx, current.Endpoint, current.Credential, project)
}
