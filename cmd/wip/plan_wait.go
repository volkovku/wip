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

func planWait(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.WaitPlan(ctx, rpc.PlanSelector{SessionID: op.SessionID, Revision: op.Revision, Answers: op.Answers})
	if err != nil {
		return planError(err)
	}
	if result.Decision == "rejected" {
		return fmt.Errorf("plan revision %d rejected. %s", result.Revision, cli.TerminalText(result.Reason))
	}
	if result.Decision != "approved" && !(op.Answers && result.Decision == "answered") {
		return fmt.Errorf("plan revision %d %s", result.Revision, result.Decision)
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.SessionID, result.Revision, result.Decision)
	if err == nil {
		writeAnswers(os.Stdout, result.Answers)
	}
	return err
}
