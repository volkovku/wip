package main

import (
	"context"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planDraft(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.DraftPlan(ctx, op.SessionID)
	return writeDecision(op.JSON, result, err)
}
