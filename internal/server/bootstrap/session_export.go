package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ExportSession(ctx context.Context, session string) (rpc.SessionExport, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.SessionExport{}, err
	}
	return rpc.ExportSession(ctx, current.Endpoint, current.Credential, session)
}
