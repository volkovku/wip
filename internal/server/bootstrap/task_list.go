package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func TaskList(ctx context.Context, selector string) (rpc.TaskList, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.TaskList{}, err
	}
	return rpc.GetTaskList(ctx, current.Endpoint, current.Credential, selector)
}
