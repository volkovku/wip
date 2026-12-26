package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func stepStart(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.StartStep(ctx, rpc.StepStartParams{SessionID: op.SessionID, Name: op.Name, TaskID: op.TaskID})
	if err != nil {
		return stepError(err)
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.StepID)
	return err
}

func stepError(err error) error {
	var rejected *rpc.Error
	if errors.As(err, &rejected) {
		switch rejected.Code {
		case rpc.CodeSessionNotFound:
			return errors.New("session not found. Check --session-id")
		case rpc.CodeTaskNotFound:
			return errors.New("task not found. Check --task-id and --session-id")
		case rpc.CodeStepNotFound:
			return errors.New("step not found. Check the step ID and --session-id")
		case rpc.CodeStepFinished:
			return errors.New("step already finished. Start a new step to retry")
		case rpc.CodeScopeClosed:
			return errors.New("session or task closed. Check the selected scope")
		}
	}
	return err
}
