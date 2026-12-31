package main

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionHistory(ctx context.Context, op cli.Operation) error {
	history, err := bootstrap.History(ctx, rpc.HistoryParams{SessionID: op.SessionID, TaskID: op.TaskID, Commands: op.Commands})
	if err != nil {
		return stepError(err)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Project %s · session %s", cli.TerminalText(history.ProjectID), history.SessionID)
	if history.TaskID != nil {
		fmt.Fprintf(&text, " · task #%d", *history.TaskID)
	}
	fmt.Fprintln(&text)
	if history.Commands != nil {
		writeCommands(&text, *history.Commands)
	}
	for _, event := range history.Events {
		fmt.Fprintf(&text, "Event #%d · call #%d · %s · %s", event.ID, event.InvocationID, event.Time, cli.TerminalText(event.Kind))
		if event.TaskID != nil {
			fmt.Fprintf(&text, " · task #%d", *event.TaskID)
		}
		if event.StepID != nil {
			fmt.Fprintf(&text, " · step #%d", *event.StepID)
		}
		if event.Revision != nil {
			fmt.Fprintf(&text, " · revision %d", *event.Revision)
		}
		if event.Actor != "" {
			fmt.Fprintf(&text, " · %s", cli.TerminalText(event.Actor))
		}
		if event.Outcome != "" {
			fmt.Fprintf(&text, " · %s", event.Outcome)
		}
		if event.Observed {
			fmt.Fprint(&text, " · observed")
		}
		fmt.Fprintln(&text)
		writeAnswers(&text, event.Answers)
		if r := event.Testing; r != nil {
			fmt.Fprintf(&text, "%s · decision #%d · %s · %s\n", r.Summary(), r.ReviewID, cli.TerminalText(r.Revision), cli.TerminalText(r.Digest))
		}
		if event.Text != "" {
			fmt.Fprintln(&text, cli.TerminalText(event.Text))
		}
		if event.Reason != "" {
			fmt.Fprintln(&text, cli.TerminalText(event.Reason))
		}
		if event.TaskReview != nil {
			writeTaskReview(&text, *event.TaskReview)
		}
		if batch := event.CorrectionBatch; batch != nil {
			for _, item := range batch.Corrections {
				fmt.Fprintf(&text, "Review #%d · finding #%d · %s · %s · %s\n", batch.ReviewID, item.Finding, cli.TerminalText(item.Location), cli.TerminalText(item.Trigger), cli.TerminalText(item.Check))
			}
		}
		if report := event.CorrectionCheck; report != nil {
			fmt.Fprintf(&text, "Review #%d · finding #%d · %s · %s\n", report.ReviewID, report.Finding, cli.TerminalText(*report.SourceRevision), cli.TerminalText(*report.SourceDigest))
			writeSummary(&text, report.CheckSummary)
		}
		writeHandoff(&text, event.Report)
		if event.Checkpoint != nil {
			writeCheckpoint(&text, event.Checkpoint)
		}
		if review := event.Review; review != nil {
			fmt.Fprintln(&text, "Review", review.Decision)
			writeReviewSource(&text, review)
			for _, finding := range review.Findings {
				fmt.Fprintln(&text, cli.TerminalText(finding))
			}
		}
		if report := event.CheckReport; report != nil {
			if report.TestingStepID != 0 {
				fmt.Fprintf(&text, "Testing step #%d\n", report.TestingStepID)
			}
			writeReports(&text, []rpc.CheckSummary{report.CheckSummary})
			fmt.Fprintln(&text, "Started", report.StartedAt)
			for _, field := range []struct {
				label string
				value *string
			}{
				{"Source revision", report.SourceRevision}, {"Source digest", report.SourceDigest}, {"Command", report.Command}, {"Notes", report.Notes},
			} {
				if field.value != nil {
					fmt.Fprintln(&text, field.label, cli.TerminalText(*field.value))
				}
			}
			if report.Evidence != nil {
				for _, ref := range *report.Evidence {
					fmt.Fprintln(&text, "Evidence", cli.TerminalText(ref))
				}
			}
		}
	}
	return writePlan(op.JSON, history, text.String())
}
func writeCommands(text *strings.Builder, log rpc.CommandLog) {
	totals := func(label string, counts rpc.CommandTotals) {
		fmt.Fprintf(text, "%s · %d calls · server %d ms · client %d ms · %d response bytes\n", label, counts.Count, counts.ServerMS, counts.ClientMS, counts.ResponseBytes)
		for _, list := range []map[string]int{counts.ByCommand, counts.ByOutcome} {
			keys := make([]string, 0, len(list))
			for name := range list {
				keys = append(keys, name)
			}
			sort.Strings(keys)
			for _, name := range keys {
				fmt.Fprintf(text, "  %s %d\n", cli.TerminalText(name), list[name])
			}
		}
	}
	totals("Work", log.Work)
	totals("Retrospective and after-finish calls", log.Other)
	for _, call := range log.Rows {
		fmt.Fprintf(text, "Call #%d · %s · %s · %s · %s", call.ID, cli.TerminalText(call.Command), call.Origin, call.Outcome, call.Started)
		if call.Finished != "" {
			fmt.Fprintf(text, " to %s", call.Finished)
		}
		if call.Retrospective {
			fmt.Fprint(text, " · retrospective")
		}
		if call.AfterFinish {
			fmt.Fprint(text, " · after finish")
		}
		if call.TaskID != nil {
			fmt.Fprintf(text, " · task #%d", *call.TaskID)
		}
		if call.StepID != nil {
			fmt.Fprintf(text, " · step #%d", *call.StepID)
		}
		if call.Actor != "" {
			fmt.Fprintf(text, " · %s", cli.TerminalText(call.Actor))
		}
		if call.ErrorCode != "" {
			fmt.Fprintf(text, " · error %s", cli.TerminalText(call.ErrorCode))
		}
		if call.DurationMS != nil {
			fmt.Fprintf(text, " · %d ms", *call.DurationMS)
		}
		if call.ResponseBytes != nil {
			fmt.Fprintf(text, " · %d bytes", *call.ResponseBytes)
		}
		fmt.Fprintln(text)
	}
}
