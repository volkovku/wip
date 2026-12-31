package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionNext(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.SessionNext(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	actor := result.Actor
	if actor == "owner" || actor == "agent" {
		actor = strings.ToUpper(actor[:1]) + actor[1:]
	}
	text := fmt.Sprintf("%s · %d/%d tasks complete\n%s · %s\n", cli.TerminalText(result.Goal), result.Completed, result.Total, cli.TerminalText(actor), cli.TerminalText(result.Reason))
	if result.TaskID != nil {
		text += fmt.Sprintf("Details available via wip task-show %d --session-id %s\n", *result.TaskID, result.SessionID)
	}
	if task := result.DeliveryTask; task != nil {
		text += fmt.Sprintf("#%d %s %s\n", task.TaskID, task.Status, taskLabel(*task, time.Now()))
	}
	if task := result.TestingTask; task != nil {
		text += fmt.Sprintf("#%d %s %s\n", task.TaskID, task.Status, taskLabel(*task, time.Now()))
	}
	if a := result.ReviewAttempt; a != nil {
		text += fmt.Sprintf("Review · %s · step %d · started %s\n", a.Actor, a.StepID, a.StartedAt)
	}
	if result.ReviewTaskID != 0 {
		text += fmt.Sprintf("[review] wip task-show %d --session-id %s\n", result.ReviewTaskID, result.SessionID)
	}
	var corrections strings.Builder
	if result.Draft != nil {
		fmt.Fprintf(&corrections, "Active revision %d · Draft revision %d %s\n", *result.Revision, result.Draft.Revision, result.Draft.Approval)
		switch result.Draft.QuestionState {
		case "answer":
			fmt.Fprintf(&corrections, "Answer questions on Full plan for revision %d\n", result.Draft.Revision)
		case "revise":
			fmt.Fprintf(&corrections, "Read answers on Full plan for revision %d\n", result.Draft.Revision)
		default:
			if result.Draft.Approval == "pending" {
				fmt.Fprintf(&corrections, "Owner · Approve revision %d or discard the draft\n", result.Draft.Revision)
			} else {
				fmt.Fprintln(&corrections, cli.TerminalText(result.Draft.Reason))
			}
		}
	}
	writeCorrections(&corrections, result.Corrections)
	return writePlan(op.JSON, result, text+corrections.String())
}
