package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionStats(ctx context.Context, op cli.Operation) error {
	stats, err := bootstrap.SessionStats(ctx, rpc.StatsParams{SessionID: op.SessionID, Page: op.Stats.Page, Stage: op.Stats.Stage})
	if err != nil {
		var rejection *rpc.Error
		if errors.As(err, &rejection) && rejection.Code == rpc.CodeSessionNotFound {
			return errors.New("session not found. Check --session-id")
		}
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(stats)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Session %s · %s\nObserved %s\n", stats.SessionID, cli.TerminalText(stats.ProjectID), stats.ObservedAt)
	fmt.Fprintf(&text, "Wall %s\n", rpc.FormatWork(stats.WallUS))
	if stats.ActiveUS == nil {
		fmt.Fprintln(&text, "Active work unknown")
	} else {
		fmt.Fprintf(&text, "Active work %s (%s)\n", rpc.FormatWork(*stats.ActiveUS), stats.Coverage)
	}
	fmt.Fprintf(&text, "Non-work %s\n", rpc.FormatWork(stats.NonWorkUS))
	writeStatsGroups(&text, stats)
	writeStatsCommands(&text, stats.Commands)
	text.WriteString(cli.UsageText(stats.Usage))
	if stats.OutsideUS > 0 {
		fmt.Fprintf(&text, "Outside wall %s\n", rpc.FormatWork(stats.OutsideUS))
	}
	_, err = fmt.Fprint(os.Stdout, text.String())
	return err
}

func writeStatsGroups(text *strings.Builder, stats rpc.SessionStats) {
	fmt.Fprintln(text, "Stages")
	for _, g := range stats.Stages {
		fmt.Fprintf(text, "  %s %s · %d attempts\n", statsLabel(g.Key), rpc.FormatWork(g.ElapsedUS), g.Attempts)
	}
	fmt.Fprintf(text, "Shared time subtracted %s\n", rpc.FormatWork(stats.OverlapUS))
	for _, g := range stats.Waits {
		fmt.Fprintf(text, "  %s %s\n", statsLabel(g.Key), rpc.FormatWork(g.ElapsedUS))
	}
	for _, group := range []struct {
		name   string
		values []rpc.StatsGroup
	}{{"Actors", stats.Actors}, {"Sources", stats.Sources}} {
		fmt.Fprintf(text, "%s (non-additive)\n", group.name)
		for _, g := range group.values {
			label := g.Key
			if g.Source != nil {
				label = g.Source.Revision + " / " + g.Source.Digest
			}
			if label == "" {
				label = "unknown"
			}
			if g.Truncated {
				label += " (truncated)"
			}
			fmt.Fprintf(text, "  %s %s\n", cli.TerminalText(label), rpc.FormatWork(g.ElapsedUS))
		}
	}
	if more := stats.ActorTotal - len(stats.Actors); more > 0 {
		fmt.Fprintf(text, "%d more actors\n", more)
	}
	if more := stats.SourceTotal - len(stats.Sources); more > 0 {
		fmt.Fprintf(text, "%d more sources\n", more)
	}
	c := stats.Counts
	fmt.Fprintf(text, "Attempts %d · failures %d · cancelled %d · interrupted %d · retries %d\n", c.Attempts, c.Failures, c.Cancelled, c.Interrupted, c.Retries)
	fmt.Fprintf(text, "Review requests %d · decisions %d · findings %d · untimed %d\n", c.Requests, c.Reviews, c.Findings, c.Untimed)
	fmt.Fprintf(text, "Page %d · %d events · %d omitted\n", stats.Page.Number, stats.Page.Total, stats.Page.Omitted)
	for _, page := range []int64{stats.Page.Previous, stats.Page.Next} {
		if page == 0 {
			continue
		}
		fmt.Fprintf(text, "wip session-stats --session-id %s --page %d", stats.SessionID, page)
		if stats.Stage != "" {
			fmt.Fprintf(text, " --stage %s", stats.Stage)
		}
		fmt.Fprintln(text)
	}
	for _, d := range stats.Details {
		fmt.Fprintf(text, "Event #%d %s", d.EventID, d.Kind)
		if d.StepID != 0 {
			fmt.Fprintf(text, " · step #%d", d.StepID)
		}
		if d.Stage != "" {
			fmt.Fprintf(text, " · %s", statsLabel(d.Stage))
		}
		if d.Outcome != "" {
			fmt.Fprintf(text, " · %s", d.Outcome)
		}
		if d.ElapsedUS != nil {
			fmt.Fprintf(text, " · %s", rpc.FormatWork(*d.ElapsedUS))
		}
		if d.RetryOf != 0 {
			fmt.Fprintf(text, " · Retry of event #%d", d.RetryOf)
		}
		for _, link := range []struct {
			label string
			id    int64
		}{{"Task", d.TaskID}, {"Revision", d.Revision}, {"Round", d.Round}, {"Finding", d.Finding}, {"Testing step", d.TestingStepID}, {"Review event", d.ReviewID}, {"Report event", d.ReportEventID}, {"Finish event", d.FinishEventID}, {"Registration event", d.RegistrationID}, {"Invalidated by event", d.InvalidatedBy}, {"Superseded by event", d.SupersededBy}} {
			if link.id > 0 {
				fmt.Fprintf(text, " · %s #%d", link.label, link.id)
			}
		}
		if d.Actor != "" {
			fmt.Fprintf(text, " · %s", cli.TerminalText(d.Actor))
		}
		if d.Source != nil {
			fmt.Fprintf(text, " · %s / %s", cli.TerminalText(d.Source.Revision), cli.TerminalText(d.Source.Digest))
		}
		if d.Truncated {
			fmt.Fprint(text, " (truncated)")
		}
		if d.ObservedEnd {
			fmt.Fprint(text, " · Observed end")
		}
		fmt.Fprintln(text)
	}
}

func statsLabel(key string) string {
	return strings.ToUpper(key[:1]) + strings.ReplaceAll(key[1:], "_", " ")
}

func writeStatsCommands(text *strings.Builder, commands rpc.StatsCommands) {
	fmt.Fprintln(text, "CLI activity")
	for _, scope := range commands.Scopes {
		fmt.Fprintf(text, "%s · %d calls · server %d ms · client %d ms · %d bytes · unknown duration %d · unknown size %d\n", statsLabel(scope.Scope), scope.Count, scope.ServerMS, scope.ClientMS, scope.ResponseBytes, scope.UnknownDuration, scope.UnknownBytes)
		for _, group := range commands.Groups {
			if group.Scope == scope.Scope {
				fmt.Fprintf(text, "  %s %s · %d calls · server %d ms · client %d ms · %d bytes · unknown duration %d · unknown size %d\n", cli.TerminalText(group.Command), group.Outcome, group.Count, group.ServerMS, group.ClientMS, group.ResponseBytes, group.UnknownDuration, group.UnknownBytes)
			}
		}
	}
	if commands.Omitted > 0 {
		fmt.Fprintf(text, "%d more command groups\n", commands.Omitted)
	}
}
