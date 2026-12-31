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

func taskList(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.TaskList(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	var text strings.Builder
	now := time.Now()
	for _, task := range result.Tasks {
		fmt.Fprintf(&text, "#%d %s %s\n", task.TaskID, task.Status, taskLabel(task, now))
	}
	return writePlan(op.JSON, result, text.String())
}

func workText(work *rpc.WorkTime) string {
	return workAt(work, time.Now())
}

func workAt(work *rpc.WorkTime, now time.Time) string {
	if now.IsZero() && work.RunningSince != "" {
		return rpc.FormatWork(work.ElapsedUS) + " · running since " + work.RunningSince
	}
	return rpc.FormatWork(work.Elapsed(now))
}

func taskLabel(task rpc.TaskSummary, now time.Time) string {
	text := cli.TerminalText(task.Summary)
	if d := task.Delivery; d != nil {
		text = fmt.Sprintf("[delivery] %s · review #%d", text, d.ReviewID)
		if d.StepID != 0 {
			elapsed := rpc.FormatWork(d.ElapsedUS)
			if task.Work != nil {
				elapsed = workAt(task.Work, now)
			}
			if task.Status == "active" {
				text += " · started " + d.StartedAt
			}
			text += fmt.Sprintf(" · %s · %s", cli.TerminalText(d.Actor), elapsed)
			if d.Outcome != "" {
				text += " · " + d.Outcome
			}
		}
		return text
	}
	if round := task.Testing; round != nil {
		text = fmt.Sprintf("[testing] %s · decision #%d", text, round.ReviewID)
		if a := round.Attempt; a != nil {
			text += fmt.Sprintf(" · %s · step %d", a.Actor, a.StepID)
			if a.Outcome != "" {
				text += " · " + a.Outcome
			}
		}
		if task.Work != nil {
			text += " · " + workAt(task.Work, now)
		}
		if round.Superseded {
			text += " · superseded"
		}
		return text
	}
	if !task.ReviewTask {
		return text
	}
	text = "[review] " + text
	if task.ReviewTarget != 0 {
		text += fmt.Sprintf(" · task #%d", task.ReviewTarget)
	}
	if task.ReviewID != 0 {
		text += fmt.Sprintf(" · decision #%d", task.ReviewID)
	}
	if task.Finding != 0 {
		text += fmt.Sprintf(" · finding #%d", task.Finding)
	}
	if a := task.ReviewAttempt; a != nil {
		text += fmt.Sprintf(" · %s · step %d", a.Actor, a.StepID)
		if a.Outcome != "" {
			text += " · " + a.Outcome
		}
	}
	if task.Work != nil {
		text += " · " + workAt(task.Work, now)
	}
	if task.ReviewSuperseded {
		text += " · superseded by reopening"
	}
	return text
}
