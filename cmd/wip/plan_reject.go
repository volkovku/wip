package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planReject(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.RejectPlan(ctx, rpc.PlanDecisionParams{SessionID: op.SessionID, Revision: *op.Revision, Actor: op.Actor, Reason: op.Reason})
	return writeDecision(op.JSON, result, err)
}
