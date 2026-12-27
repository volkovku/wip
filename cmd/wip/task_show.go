package main

import (
	"context"
	"fmt"
	"strings"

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
	bodyText := func(value string) string {
		lines := strings.Split(value, "\n")
		for i, line := range lines {
			lines[i] = cli.TerminalText(line)
		}
		return strings.Join(lines, "\n")
	}
	fmt.Fprintf(&text, "#%d %s\nStatus %s\nVersion %d\n", task.TaskID, cli.TerminalText(task.Summary), task.Status, task.Version)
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
	section("Examples", task.Examples)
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
