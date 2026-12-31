package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskShow(ctx context.Context, op cli.Operation) error {
	task, err := bootstrap.TaskShow(ctx, op.SessionID, *op.TaskID)
	if err != nil {
		return stepError(err)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "#%d %s\nStatus %s\nVersion %d\n", task.TaskID, taskLabel(task.TaskSummary, time.Now()), task.Status, task.Version)
	if task.Work != nil && !task.ReviewTask && task.Delivery == nil && task.Testing == nil {
		fmt.Fprintln(&text, "Work", workText(task.Work))
	}
	if a := task.ReviewAttempt; a != nil {
		fmt.Fprintf(&text, "Step %d · started %s\n", a.StepID, a.StartedAt)
		if a.FinishedAt != "" {
			fmt.Fprintln(&text, "Finished", a.FinishedAt)
		}
	}
	if round := task.Testing; round != nil {
		fmt.Fprintf(&text, "Source %s · %s\n", cli.TerminalText(round.Revision), cli.TerminalText(round.Digest))
		if a := round.Attempt; a != nil {
			fmt.Fprintf(&text, "Step %d · started %s\n", a.StepID, a.StartedAt)
			if a.FinishedAt != "" {
				fmt.Fprintln(&text, "Finished", a.FinishedAt)
			}
		}
	}
	if d := task.Delivery; d != nil {
		fmt.Fprintln(&text, "Destination", cli.TerminalText(d.Destination))
		if d.StepID != 0 {
			fmt.Fprintf(&text, "Step %d · started %s\n", d.StepID, d.StartedAt)
			if d.FinishedAt != "" {
				fmt.Fprintln(&text, "Finished", d.FinishedAt)
			}
		}
	}
	if task.BlockReason != nil {
		fmt.Fprintln(&text, "Block", cli.TerminalText(*task.BlockReason))
	}
	if len(task.UnmetPrerequisites) > 0 {
		fmt.Fprint(&text, "Requires")
		for _, id := range task.UnmetPrerequisites {
			fmt.Fprintf(&text, " #%d", id)
		}
		fmt.Fprintln(&text)
	}
	if task.Claim != nil {
		fmt.Fprintf(&text, "Claim %s · step %d\n", cli.TerminalText(task.Claim.Actor), task.Claim.StepID)
	}
	if task.Details != "" {
		fmt.Fprintln(&text, bodyText(task.Details))
	}
	rules := func(label string, items []rpc.Rule) {
		for _, item := range items {
			fmt.Fprintf(&text, "%s %d\n%s\n", label, item.ID, bodyText(item.Text))
		}
	}
	section := func(label string, body *string) {
		if body != nil {
			fmt.Fprintf(&text, "%s\n%s\n", label, bodyText(*body))
		}
	}
	rules("Shared requirement", task.SharedRequirements)
	rules("Requirement", task.Requirements)
	if task.Examples != nil {
		fmt.Fprintf(&text, "Examples\n%s\n", exampleText(*task.Examples))
	}
	rules("Criterion", task.Criteria)
	section("Session checks", task.SessionChecks)
	section("Task checks", task.Checks)
	writeReports(&text, task.LatestReports)
	if task.TaskReview != nil {
		fmt.Fprintf(&text, "Review event #%d\n", task.TaskReview.EventID)
		writeTaskReview(&text, task.TaskReview.Report)
	}
	writeCorrections(&text, task.Corrections)
	writeHandoff(&text, task.Handoff)
	return writePlan(op.JSON, task, text.String())
}
func writeHandoff(text *strings.Builder, report *rpc.Handoff) {
	if report != nil {
		fmt.Fprintln(text, "Handoff from", cli.TerminalText(report.Reporter))
		for _, part := range []struct {
			label string
			items []string
		}{{"Done", report.Done}, {"Remaining", report.Remaining}, {"Decisions", report.Decisions}, {"Uncertainties", report.Uncertainties}} {
			if len(part.items) > 0 {
				fmt.Fprintln(text, part.label)
			}
			for _, item := range part.items {
				fmt.Fprintln(text, cli.TerminalText(item))
			}
		}
	}
}

func bodyText(value string) string {
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		lines[i] = cli.TerminalText(line)
	}
	return strings.Join(lines, "\n")
}

// Keep layout tabs literal while escaping other controls as in task details.
func exampleText(value string) string {
	parts := strings.Split(value, "\t")
	for i, part := range parts {
		parts[i] = bodyText(part)
	}
	return strings.Join(parts, "\t")
}
