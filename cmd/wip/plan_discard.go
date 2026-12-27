package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planDiscard(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.DiscardPlan(ctx, rpc.PlanDecisionParams{SessionID: op.SessionID, Revision: *op.Revision, Actor: op.Actor})
	return writeDecision(op.JSON, result, err)
}
