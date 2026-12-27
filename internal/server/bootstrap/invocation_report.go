package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ReportRejection(ctx context.Context, report rpc.ClientRejection) error {
	current, err := runningServer(ctx)
	if err != nil {
		return err
	}
	return rpc.ReportRejection(ctx, current.Endpoint, current.Credential, report)
}
