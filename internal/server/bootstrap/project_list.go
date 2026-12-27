package bootstrap

import (
	"context"
	"github.com/volkovku/wip/internal/rpc"
)

func ListProjects(ctx context.Context) ([]rpc.ProjectSummary, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return nil, err
	}
	return rpc.ListProjects(ctx, current.Endpoint, current.Credential)
}
