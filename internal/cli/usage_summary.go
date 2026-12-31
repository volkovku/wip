package cli

import (
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

func UsageTotalsText(t *rpc.UsageTotals) string {
	if t == nil {
		return "unknown"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%d requests · %d gaps", t.Requests, t.Gaps)
	if t.Requests == 0 {
		return text.String() + " · usage unknown"
	}
	fmt.Fprintf(&text, " · Input %d · Output %d", t.Input, t.Output)
	if t.Partial {
		text.WriteString(" · partial")
	}
	if t.Cached == nil {
		text.WriteString(" · Cache unknown")
	} else {
		fmt.Fprintf(&text, " · Cached %d · Uncached %d · Cache share %s", *t.Cached, *t.Uncached, t.ShareText())
	}
	fmt.Fprintf(&text, " · Cache measured for %d of %d requests · %d of %d input", t.KnownRequests, t.Requests, t.KnownInput, t.Input)
	return text.String()
}

// UsageText renders the same bounded summary for usage-summary and statistics.
func UsageText(s *rpc.UsageSummary) string {
	if s == nil {
		return "Reported usage · unknown\n"
	}
	var text strings.Builder
	fmt.Fprintln(&text, "Reported usage")
	fmt.Fprintln(&text, UsageTotalsText(&s.Totals))
	fmt.Fprintf(&text, "%d reporting workers\n", s.Workers)
	if peak := s.Peak; peak != nil {
		fmt.Fprintf(&text, "Peak input · %s / %s · %d\n", peak.WorkerID, peak.SampleID, peak.Input)
	}
	if len(s.TopUncached) > 0 {
		text.WriteString("Largest uncached requests")
		if s.Totals.Partial {
			text.WriteString(" · partial")
		}
		text.WriteByte('\n')
	}
	for _, p := range s.TopUncached {
		fmt.Fprintf(&text, "%s / %s · %d\n", p.WorkerID, p.SampleID, *p.Uncached)
	}
	for _, gap := range s.Gaps {
		fmt.Fprintf(&text, "%s · %d\n", gap.Reason, gap.Count)
	}
	for _, d := range []struct {
		name   string
		groups rpc.UsageGroups
	}{
		{"actor", s.Actors}, {"worker", s.ByWorker}, {"task", s.Tasks}, {"stage", s.Stages}, {"excluded", s.Excluded},
	} {
		if len(d.groups.Rows) == 0 {
			continue
		}
		fmt.Fprintln(&text, d.name)
		for _, g := range d.groups.Rows {
			fmt.Fprintln(&text, g.Name, UsageTotalsText(&g.UsageTotals))
		}
		if d.groups.Omitted > 0 {
			fmt.Fprintf(&text, "%d omitted · usage-list --group %s --offset 20\n", d.groups.Omitted, d.name)
		}
	}
	return text.String()
}
