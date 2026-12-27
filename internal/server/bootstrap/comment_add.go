package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func AddComment(ctx context.Context, params rpc.NoteParams) (rpc.NoteResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.NoteResult{}, err
	}
	return rpc.AddComment(ctx, current.Endpoint, current.Credential, params)
}
