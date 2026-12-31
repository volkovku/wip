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
	result, err := bootstrap.StartStep(ctx, rpc.StepStartParams{SessionID: op.SessionID, Name: op.Name, TaskID: op.TaskID, DeliveryTask: op.DeliveryTask, ReviewTask: op.ReviewTask, TestingTask: op.TestingTask, Actor: op.Actor})
	return writeStepStart(op.JSON, result, err)
}

func writeStepStart(jsonMode bool, result rpc.StepStartResult, err error) error {
	if err != nil {
		return stepError(err)
	}
	if jsonMode {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.StepID)
	return err
}

func stepError(err error) error {
	var rejected *rpc.Error
	if errors.As(err, &rejected) {
		switch rejected.Code {
		case rpc.CodeMethodNotFound:
			return errors.New("Method not found")
		case rpc.CodeStaleRevision:
			return rpc.ErrStaleRevision
		case rpc.CodeSessionNotFound:
			return errors.New("session not found. Check --session-id")
		case rpc.CodePlanNotFound:
			return errors.New("no plan. Import a plan first")
		case rpc.CodeApprovalRequired:
			return rpc.ErrApprovalRequired
		case rpc.CodeInvalidCorrection, rpc.CodeStaleReview, rpc.CodeStaleSource, rpc.CodeCheckpointNotFound, rpc.CodeStaleCheckpoint, rpc.CodeSourceConflict, rpc.CodeSessionPending, rpc.CodeSessionPaused, rpc.CodeSessionNotPaused, rpc.CodeTaskEvidencePending, rpc.CodeTaskClaimed, rpc.CodeStaleTask, rpc.CodeTaskBlocked, rpc.CodeAlreadyBlocked, rpc.CodeNotBlocked, rpc.CodeTaskTooLarge, rpc.CodeTaskOpen:
			return errors.New(cli.TerminalText(rejected.Message))
		case rpc.CodeTaskNotFound:
			return errors.New("task not found. Check the task ID and --session-id")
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
