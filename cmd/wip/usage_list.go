package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func usageList(ctx context.Context, op cli.Operation) error {
	page, err := bootstrap.UsageList(ctx, op.UsageSelector)
	if err != nil {
		var rejected *rpc.Error
		if errors.As(err, &rejected) && rejected.Code == rpc.CodeUsageNotFound {
			return rpc.ErrUsageNotFound
		}
		return stepError(err)
	}
	var text strings.Builder
	fmt.Fprintln(&text, "Reported usage · whole session")
	fmt.Fprintln(&text, cli.UsageTotalsText(page.Totals))
	if page.Group != "" {
		fmt.Fprintln(&text, page.Group)
		for _, group := range page.Groups {
			fmt.Fprintln(&text, group.Name, cli.UsageTotalsText(&group.UsageTotals))
		}
	}
	for _, sample := range page.Samples {
		fmt.Fprintf(&text, "%s / %s · %s · revision %d · %s · %s", sample.WorkerID, sample.SampleID, sample.Actor, sample.Revision, sample.Stage, sample.ObservedAt)
		if sample.TaskID != nil {
			fmt.Fprintf(&text, " · task #%d", *sample.TaskID)
		}
		if sample.StepID != nil {
			fmt.Fprintf(&text, " · step #%d", *sample.StepID)
		}
		if sample.Reason != "" {
			fmt.Fprintf(&text, " · gap %s\n", sample.Reason)
			continue
		}
		fmt.Fprintf(&text, " · Input %d · Output %d", *sample.Input, *sample.Output)
		if sample.Cached != nil {
			fmt.Fprintf(&text, " · Cached %d · Uncached %d\n", *sample.Cached, *sample.Input-*sample.Cached)
		} else {
			fmt.Fprintln(&text, " · Cache unknown")
		}
	}
	if page.Omitted > 0 {
		fmt.Fprintf(&text, "%d more · --offset %d\n", page.Omitted, page.Offset+int64(len(page.Groups)+len(page.Samples)))
	}
	return writePlan(op.JSON, page, text.String())
}
