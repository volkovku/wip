package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionContext(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.SessionContext(ctx, op.SessionID, op.TaskID, op.View)
	if err != nil {
		var rejected *rpc.Error
		if errors.As(err, &rejected) && rejected.Code == rpc.CodeMethodNotFound {
			return errors.New("Method not found. Use session-next, session-status, checkpoint-show and task-show for older servers.")
		}
		return stepError(err)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s · %s · %s\n%s · %s\n%s\n", result.SessionID, cli.TerminalText(result.ProjectID), result.State, cli.TerminalText(result.Branch), cli.TerminalText(result.WorkingTree), cli.TerminalText(result.Goal))

	if result.Revision == nil {
		fmt.Fprintln(&text, "No plan")
	} else {
		fmt.Fprintf(&text, "Revision %d · %s · %d/%d complete · %d blocked\n", *result.Revision, *result.Approval, result.Completed, result.Total, result.Blocked)
	}
	if result.Work != nil {
		fmt.Fprintln(&text, "Work", workText(result.Work))
	}
	if draft := result.Draft; draft != nil {
		fmt.Fprintf(&text, "Draft %d · %s %s\n", draft.Revision, draft.Approval, cli.TerminalText(draft.Reason))
	}
	fmt.Fprintf(&text, "%s · %s · %s\n", result.Action, cli.TerminalText(result.Actor), cli.TerminalText(result.Reason))
	if result.ReviewTaskID != 0 {
		fmt.Fprintf(&text, "Review task #%d\n", result.ReviewTaskID)
	}
	if delivery := result.DeliveryTask; delivery != nil {
		fmt.Fprintf(&text, "Delivery task #%d · review #%d · %s\n", delivery.TaskID, delivery.Delivery.ReviewID, cli.TerminalText(delivery.Delivery.Destination))
	}
	if testing := result.TestingTask; testing != nil && (result.Task == nil || result.Task.TaskID != testing.TaskID) {
		fmt.Fprintf(&text, "Task #%d · %s · %s\n", testing.TaskID, testing.Status, taskLabel(*testing, time.Now()))
	}
	if task := result.Task; task != nil {
		label := cli.TerminalText(task.Summary)
		if task.Testing != nil {
			label = taskLabel(task.TaskSummary, time.Now())
		}
		fmt.Fprintf(&text, "Task #%d · %s · version %d · %s\n", task.TaskID, task.Status, task.Version, label)
		if task.Work != nil && task.Testing == nil {
			fmt.Fprintln(&text, "Task work", workText(task.Work))
		}
		if a := task.ReviewAttempt; a != nil {
			fmt.Fprintf(&text, "Review · %s · step %d\n", a.Actor, a.StepID)
		}
		if task.Claim != nil {
			fmt.Fprintf(&text, "Claim · %s · step %d\n", cli.TerminalText(task.Claim.Actor), task.Claim.StepID)
		}
		if task.BlockReason != nil {
			fmt.Fprintln(&text, cli.TerminalText(*task.BlockReason))
		}
		if len(task.UnmetPrerequisites) > 0 {
			fmt.Fprintf(&text, "Unmet prerequisites %v · %d omitted\n", task.UnmetPrerequisites, task.OmittedPrerequisites)
		}
	}
	for _, claim := range result.Claims {
		fmt.Fprintf(&text, "#%d · %s · step %d\n", claim.TaskID, cli.TerminalText(claim.Actor), claim.StepID)
	}
	for _, block := range result.Blockers {
		fmt.Fprintf(&text, "#%d · blocked · %s\n", block.TaskID, cli.TerminalText(block.Reason))
	}
	if result.OmittedClaims+result.OmittedBlockers > 0 {
		fmt.Fprintf(&text, "Omitted %d claims and %d blockers\n", result.OmittedClaims, result.OmittedBlockers)
	}
	writeContextCheckpoint(&text, result.Checkpoint)
	if result.Source != nil {
		fmt.Fprintf(&text, "Source %s · %s\n", cli.TerminalText(result.Source.Revision), cli.TerminalText(result.Source.Digest))
	}
	fmt.Fprintf(&text, "Session checks · %d required · %d pending\n", result.Checks.Required, result.Checks.Pending)
	if first := result.Checks.First; first != nil {
		fmt.Fprintf(&text, "Check #%d %q (%s)\n", first.Position, first.Name, first.Outcome)
	}
	if len(result.Truncated) > 0 {
		fmt.Fprintf(&text, "Abbreviated fields · %s\n", strings.Join(result.Truncated, ", "))
	}
	writeContextView(&text, result.View)
	return writePlan(op.JSON, result, text.String())
}

func writeContextCheckpoint(text *strings.Builder, cp *rpc.ContextCheckpoint) {
	if cp == nil {
		return
	}
	fmt.Fprintf(text, "Checkpoint #%d · revision %d · %s\nInitial snapshot %s\n", cp.EventID, cp.Revision, cli.TerminalText(cp.BaseCommit), cli.TerminalText(cp.InitialSnapshot))
	if cp.VerifiedSnapshot != "" {
		fmt.Fprintf(text, "Verified snapshot %s · %s\n", cli.TerminalText(cp.VerifiedSnapshot), cli.TerminalText(cp.VerifiedDigest))
	}
	if cp.TaskID != 0 {
		fmt.Fprintf(text, "Task #%d snapshot %s\n", cp.TaskID, cli.TerminalText(cp.TaskSnapshot))
	}
	if cp.Blocker != "" {
		fmt.Fprintf(text, "Blocker · %s\n", cli.TerminalText(cp.Blocker))
	}
}
