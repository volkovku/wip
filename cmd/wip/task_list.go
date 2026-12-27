package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func taskList(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.TaskList(ctx, op.SessionID)
	if err != nil {
		return stepError(err)
	}
	var text strings.Builder
	for _, task := range result.Tasks {
		fmt.Fprintf(&text, "#%d %s %s\n", task.TaskID, task.Status, cli.TerminalText(task.Summary))
	}
	return writePlan(op.JSON, result, text.String())
}
