package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func TaskShow(ctx context.Context, selector string, task int64) (rpc.TaskDetail, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	return rpc.GetTaskShow(ctx, current.Endpoint, current.Credential, selector, task)
}
