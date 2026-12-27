package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planApprove(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ApprovePlan(ctx, rpc.PlanDecisionParams{SessionID: op.SessionID, Revision: *op.Revision, Actor: op.Actor})
	return writeDecision(op.JSON, result, err)
}

func writeDecision(jsonMode bool, result rpc.PlanRevision, err error) error {
	if err != nil {
		return planError(err)
	}
	if jsonMode {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.Revision, result.Approval)
	return err
}
