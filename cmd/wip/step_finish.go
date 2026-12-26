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

func stepFinish(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.FinishStep(ctx, rpc.StepFinishParams{SessionID: op.SessionID, StepID: op.StepID, Outcome: op.Outcome})
	if err != nil {
		return stepError(err)
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.StepID, result.Outcome)
	return err
}
