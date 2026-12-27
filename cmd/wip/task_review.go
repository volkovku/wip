package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskReview(ctx context.Context, op cli.Operation) error {
	params, err := activityParams(op)
	if err != nil {
		return localInputError{err}
	}
	result, err := bootstrap.SubmitTaskReview(ctx, params)
	return writeActivity(op, result, err)
}

func writeTaskReview(text *strings.Builder, report rpc.TaskReview) {
	fmt.Fprintf(text, "Task review · %s · revision %d\n", cli.TerminalText(report.Reporter), report.Revision)
	fmt.Fprintln(text, "Source revision", cli.TerminalText(report.SourceRevision))
	fmt.Fprintln(text, "Source digest", cli.TerminalText(report.SourceDigest))
	if report.RequestID > 0 {
		fmt.Fprintf(text, "Request #%d · %s\n", report.RequestID, report.Decision)
		for i, finding := range *report.Findings {
			fmt.Fprintf(text, "Finding #%d · %s\n", i+1, cli.TerminalText(finding))
		}
	}
	if report.Risk != "" {
		fmt.Fprintln(text, "Risk", cli.TerminalText(report.Risk))
	}
}
