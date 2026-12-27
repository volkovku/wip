package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
)

func activityParams(op cli.Operation) (rpc.ReviewActivityParams, error) {
	raw := []byte(op.Activity)
	if op.Stdin {
		const limit = 8 << 20
		var err error
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, limit+1))
		if err != nil {
			return rpc.ReviewActivityParams{}, err
		}
		if len(raw) > limit {
			return rpc.ReviewActivityParams{}, errors.New("report exceeds 8 MiB")
		}
	}
	if err := op.ValidateActivity(raw); err != nil {
		return rpc.ReviewActivityParams{}, err
	}
	return rpc.ReviewActivityParams{SessionID: op.SessionID, TaskID: op.TaskID, Report: raw}, nil
}

func writeCorrections(text *strings.Builder, items []rpc.CorrectionState) {
	for _, item := range items {
		fmt.Fprintf(text, "Review #%d · finding #%d · %s\n", item.ReviewID, item.Finding, cli.TerminalText(item.Text))
		fmt.Fprintf(text, "%s · %s · %s\n", cli.TerminalText(item.Location), cli.TerminalText(item.Trigger), cli.TerminalText(item.Check))
		if item.Latest != nil {
			writeSummary(text, item.Latest.CheckSummary)
		}
	}
}

func writeActivity(op cli.Operation, result rpc.ReviewActivityResult, err error) error {
	if err != nil {
		return stepError(err)
	}
	return writePlan(op.JSON, result, fmt.Sprintf("Event #%d · revision %d\n", result.EventID, result.Revision))
}
