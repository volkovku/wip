package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func AddDecision(ctx context.Context, params rpc.NoteParams) (rpc.NoteResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.NoteResult{}, err
	}
	return rpc.AddDecision(ctx, current.Endpoint, current.Credential, params)
}
