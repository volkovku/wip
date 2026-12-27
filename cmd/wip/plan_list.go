package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func writeList(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.ListPlan(ctx, op.Method, op.Edit)
	if err != nil {
		return planError(err)
	}
	var text strings.Builder
	if result.Checks != nil {
		scope := "Session"
		if result.TaskID != 0 {
			scope = fmt.Sprintf("Task #%d", result.TaskID)
		}
		fmt.Fprintf(&text, "%s checks · revision %d\n", scope, result.Revision)
		for _, name := range *result.Checks {
			fmt.Fprintln(&text, cli.TerminalText(name))
		}
		return writePlan(op.JSON, result, text.String())
	}
	if result.Examples != nil {
		for _, example := range *result.Examples {
			fmt.Fprintf(&text, "#%d %s\n", example.ID, exampleText(example.Text))
		}
		return writePlan(op.JSON, result, text.String())
	}
	if result.Criteria != nil {
		for _, rule := range *result.Criteria {
			fmt.Fprintf(&text, "#%d %s\n", rule.ID, cli.TerminalText(rule.Text))
		}
		return writePlan(op.JSON, result, text.String())
	}
	if result.Requirements != nil {
		for _, rule := range *result.Requirements {
			scope := "shared"
			if rule.TaskID != 0 {
				scope = fmt.Sprintf("task #%d", rule.TaskID)
			}
			fmt.Fprintf(&text, "#%d %s %s\n", rule.ID, scope, cli.TerminalText(rule.Text))
		}
		return writePlan(op.JSON, result, text.String())
	}
	for _, item := range *result.Prerequisites {
		fmt.Fprintf(&text, "#%d %s\n", item.TaskID, item.Status)
	}
	return writePlan(op.JSON, result, text.String())
}
