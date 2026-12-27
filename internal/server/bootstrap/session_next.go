package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionNext(ctx context.Context, selector string) (rpc.SessionNext, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionNext{}, err
	}
	return rpc.GetSessionNext(ctx, current.Endpoint, current.Credential, selector)
}
