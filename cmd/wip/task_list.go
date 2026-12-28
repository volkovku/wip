package main

import (
	"context"
	"fmt"
	"strings"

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
	for _, task := range result.Tasks {
		fmt.Fprintf(&text, "#%d %s %s\n", task.TaskID, task.Status, taskLabel(task))
	}
	return writePlan(op.JSON, result, text.String())
}

func taskLabel(task rpc.TaskSummary) string {
	text := cli.TerminalText(task.Summary)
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
	if task.ReviewSuperseded {
		text += " · superseded by reopening"
	}
	return text
}
