package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionStatus(ctx context.Context, op cli.Operation) error {
	status, err := bootstrap.SessionStatus(ctx, op.SessionID)
	if err != nil {
		var rejection *rpc.Error
		if errors.As(err, &rejection) && rejection.Code == rpc.CodeSessionNotFound {
			return errors.New("session not found. Check --session-id")
		}
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	var text strings.Builder
	fmt.Fprintln(&text, cli.TerminalText(status.Goal))
	fmt.Fprintln(&text, "State   ", status.State)
	fmt.Fprintln(&text, "Stage   ", status.Workflow.Stage)
	fmt.Fprintf(&text, "Progress %d/%d · %d blocked\n", status.Workflow.Completed, status.Workflow.Total, status.Workflow.Blocked)
	if status.Work != nil {
		fmt.Fprintln(&text, "Work    ", workText(status.Work))
	}
	if task := status.Workflow.DeliveryTask; task != nil {
		fmt.Fprintf(&text, "#%d %s %s\n", task.TaskID, task.Status, taskLabel(*task, time.Now()))
	}
	if task := status.Workflow.TestingTask; task != nil {
		fmt.Fprintf(&text, "#%d %s %s\n", task.TaskID, task.Status, taskLabel(*task, time.Now()))
		if len(status.Workflow.Truncated) > 0 {
			fmt.Fprintf(&text, "Abbreviated source · wip task-show %d --session-id %s\n", task.TaskID, status.SessionID)
		}
	}
	if draft := status.Workflow.Draft; draft != nil {
		fmt.Fprintf(&text, "Active revision %d · Draft revision %d %s\n", *status.Workflow.Revision, draft.Revision, draft.Approval)
		if draft.Reason != "" {
			fmt.Fprintln(&text, cli.TerminalText(draft.Reason))
		}
	}
	fmt.Fprintln(&text, "Reason  ", cli.TerminalText(status.Workflow.Reason))
	fmt.Fprintln(&text, "Project ", cli.TerminalText(status.ProjectID))
	fmt.Fprintln(&text, "Branch  ", cli.TerminalText(status.Branch))
	fmt.Fprintln(&text, "Tree    ", cli.TerminalText(status.WorkingTree))
	fmt.Fprintln(&text, "Started ", status.StartedAt)
	fmt.Fprintln(&text, "Activity", status.LastActivityAt)
	if status.FinishedAt != nil {
		fmt.Fprintln(&text, "Finished", *status.FinishedAt)
	}
	if n := status.Workflow.CheckpointEventID; n > 0 {
		fmt.Fprintf(&text, "Checkpoint #%d · wip checkpoint-show --session-id %s\n", n, status.SessionID)
	}
	writeReports(&text, status.Workflow.LatestReports)
	if n := status.Workflow.OmittedReports; n > 0 {
		fmt.Fprintf(&text, "%d more agent reports. Run wip session-history --session-id %s\n", n, status.SessionID)
	}
	_, err = fmt.Fprint(os.Stdout, text.String())
	return err
}
