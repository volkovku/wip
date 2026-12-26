package bootstrap

import (
	"context"
	"errors"

	"github.com/volkovku/wip/internal/rpc"
)

func StartSession(ctx context.Context, params rpc.StartParams) (rpc.StartResult, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.StartResult{}, err
	}
	return rpc.StartSession(ctx, current.Endpoint, current.Credential, params)
}

func runningServer(ctx context.Context) (record, error) {
	owner, err := probe(ctx, 0)
	if err == nil && owner.fingerprint != "" {
		current, err := verify(ctx, owner.fingerprint)
		if err == nil {
			return current, nil
		}
	}
	return record{}, errors.New("server unavailable. Run wip server-start")
}
