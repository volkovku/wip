package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "__serve" {
		if bootstrap.Serve() != nil {
			os.Exit(1)
		}
		return
	}
	started := time.Now()
	report := func(op cli.Operation) { reportRejection(op, started) }
	run := func(op cli.Operation) error {
		err := execute(op)
		var input localInputError
		if errors.As(err, &input) || errors.Is(err, rpc.ErrRequestTooLarge) {
			report(op)
		}
		return err
	}
	os.Exit(cli.RunWithReporting(os.Args[1:], os.Stdout, os.Stderr, run, report))
}

func requestContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func execute(op cli.Operation) error {
	if op.Command == "password-status" {
		return passwordStatus(op)
	}
	if op.Command == "password-clear" {
		return passwordClear(op)
	}
	if op.Command == "password-set" {
		return passwordSet(op)
	}
	if op.Command == "plan-wait" {
		return planWait(context.Background(), op)
	}
	if op.Command == "plan-import" {
		return planImport(op)
	}
	if op.Command == "plan-validate" {
		return planValidate(op)
	}
	ctx, cancel := requestContext()
	defer cancel()
	var state rpc.State
	switch op.Command {
	case "decision-add":
		return decisionAdd(ctx, op)
	case "comment-add":
		return commentAdd(ctx, op)
	case "plan-edit":
		return editPlanGoal(ctx, op)
	case "plan-draft":
		return planDraft(ctx, op)
	case "plan-discard":
		return planDiscard(ctx, op)
	case "plan-reject":
		return planReject(ctx, op)
	case "plan-approve":
		return planApprove(ctx, op)
	case "plan-export":
		return planExport(ctx, op)
	case "plan-show":
		return planShow(ctx, op)
	case "plan-preview":
		return planPreview(ctx, op)
	case "task-edit":
		return taskEdit(ctx, op)
	case "task-move":
		return taskMove(ctx, op)
	case "task-delete":
		return taskDelete(ctx, op)
	case "check-batch":
		return checkBatch(ctx, op)
	case "check-edit":
		return checkEdit(ctx, op)
	case "check-delete":
		return checkDelete(ctx, op)
	case "check-add":
		return checkAdd(ctx, op)
	case "dependency-add":
		return dependencyAdd(ctx, op)
	case "check-list":
		return checkList(ctx, op)
	case "dependency-list":
		return dependencyList(ctx, op)
	case "dependency-remove":
		return dependencyRemove(ctx, op)
	case "requirement-add":
		return requirementAdd(ctx, op)
	case "requirement-edit":
		return requirementEdit(ctx, op)
	case "requirement-delete":
		return requirementDelete(ctx, op)
	case "requirement-list":
		return requirementList(ctx, op)
	case "criterion-map":
		return criterionMap(ctx, op)
	case "criterion-add":
		return criterionAdd(ctx, op)
	case "criterion-edit":
		return criterionEdit(ctx, op)
	case "criterion-delete":
		return criterionDelete(ctx, op)
	case "criterion-list":
		return criterionList(ctx, op)
	case "example-add":
		return exampleAdd(ctx, op)
	case "example-list":
		return exampleList(ctx, op)
	case "example-edit":
		return exampleEdit(ctx, op)
	case "example-delete":
		return exampleDelete(ctx, op)
	case "task-add":
		return taskAdd(ctx, op)
	case "task-list":
		return taskList(ctx, op)
	case "task-show":
		return taskShow(ctx, op)
	case "project-list":
		return projectList(ctx, op)
	case "session-list":
		return sessionList(ctx, op)
	case "session-pause":
		return sessionPause(ctx, op)
	case "session-resume":
		return sessionResume(ctx, op)
	case "checkpoint-patch":
		return checkpointPatch(ctx, op)
	case "checkpoint-set":
		return checkpointSet(ctx, op)
	case "checkpoint-show":
		return checkpointShow(ctx, op)
	case "session-review":
		return sessionReview(ctx, op)
	case "session-export":
		return sessionExport(ctx, op)
	case "session-finish":
		return sessionFinish(ctx, op)
	case "session-history":
		return sessionHistory(ctx, op)
	case "session-context":
		return sessionContext(ctx, op)
	case "session-next":
		return sessionNext(ctx, op)
	case "usage-summary":
		return usageSummary(ctx, op)
	case "usage-list":
		return usageList(ctx, op)
	case "usage-add":
		return usageAdd(ctx, op)
	case "session-verify":
		return sessionVerify(ctx, op)
	case "session-stats":
		return sessionStats(ctx, op)
	case "session-status":
		return sessionStatus(ctx, op)
	case "step-finish":
		return stepFinish(ctx, op)
	case "correction-add":
		return addCorrections(ctx, op)
	case "correction-check":
		return checkCorrection(ctx, op)
	case "task-review":
		return taskReview(ctx, op)
	case "task-check":
		return taskCheck(ctx, op)
	case "task-handoff":
		return taskHandoff(ctx, op)
	case "task-done":
		return taskDone(ctx, op)
	case "task-reopen":
		return taskReopen(ctx, op)
	case "task-block":
		return taskBlock(ctx, op)
	case "task-unblock":
		return taskUnblock(ctx, op)
	case "task-start":
		return taskStart(ctx, op)
	case "step-start":
		return stepStart(ctx, op)
	case "session-start":
		return sessionStart(ctx, op)
	case "server-start":
		var err error
		state, err = bootstrap.Start(ctx)
		if err != nil {
			return err
		}
	case "server-stop":
		if err := bootstrap.Stop(ctx); err != nil {
			return err
		}
		state = rpc.State{State: "stopped"}
	case "server-state":
		state = bootstrap.State(ctx)
	default:
		if bootstrap.State(ctx).State != "running" {
			return errors.New("server unavailable. Run wip server-start")
		}
		return errors.New("command execution is pending in this build")
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(state)
	}
	if op.Command == "server-start" {
		_, err := fmt.Fprintln(os.Stdout, *state.Endpoint)
		return err
	}
	if state.Endpoint != nil {
		_, err := fmt.Fprintln(os.Stdout, state.State, *state.Endpoint)
		return err
	}
	_, err := fmt.Fprintln(os.Stdout, state.State)
	return err
}
