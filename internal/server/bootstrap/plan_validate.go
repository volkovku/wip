package bootstrap

import (
	"context"

	"github.com/volkovku/wip/internal/rpc"
)

func ValidatePlan(ctx context.Context, params rpc.PlanValidationParams) (rpc.PlanValidation, error) {
	current, err := runningServer(ctx)
	if err != nil {
		return rpc.PlanValidation{}, err
	}
	return rpc.ValidatePlan(ctx, current.Endpoint, current.Credential, params)
}
