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

func checkpointShow(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ShowCheckpoint(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Checkpoint #%d · revision %d · %s\n", result.EventID, result.Report.Revision, cli.TerminalText(result.Report.Reporter))
	writeCheckpoint(&text, result.Report)
	if review := result.LatestReview; review != nil {
		if result.ReviewSuperseded {
			fmt.Fprintln(&text, "Superseded review")
		}
		fmt.Fprintf(&text, "Latest review · revision %d · %s · %s\n", review.Revision, cli.TerminalText(review.Reporter), review.Decision)
		writeReviewSource(&text, review)
	}
	return writePlan(op.JSON, result, text.String())
}

func writeReviewSource(text *strings.Builder, review *rpc.ReviewReport) {
	if review.SourceRevision != nil {
		fmt.Fprintln(text, "Source revision", cli.TerminalText(*review.SourceRevision))
		fmt.Fprintln(text, "Source digest", cli.TerminalText(*review.SourceDigest))
	}
}

func writeCheckpoint(text *strings.Builder, report *rpc.CheckpointReport) {
	fmt.Fprintln(text, "Base commit", cli.TerminalText(report.BaseCommit))
	fmt.Fprintln(text, "Initial snapshot", cli.TerminalText(report.InitialSnapshot))
	if report.VerifiedSnapshot != "" {
		fmt.Fprintln(text, "Verified snapshot", cli.TerminalText(report.VerifiedSnapshot))
		fmt.Fprintln(text, "Verified digest", cli.TerminalText(report.VerifiedDigest))
	}
	if report.TaskID > 0 {
		fmt.Fprintf(text, "Unfinished task #%d · starting snapshot %s\n", report.TaskID, cli.TerminalText(report.TaskSnapshot))
	}
	for _, ref := range report.CheckRefs {
		fmt.Fprintln(text, "Check", cli.TerminalText(ref))
	}
	var keys []string
	for key := range report.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(text, "%s=%s\n", key, cli.TerminalText(report.Environment[key]))
	}
	if report.NextAction != "" {
		fmt.Fprintln(text, "Next action", cli.TerminalText(report.NextAction))
	}
	if report.Blocker != "" {
		fmt.Fprintln(text, "Blocker", cli.TerminalText(report.Blocker))
	}
}
