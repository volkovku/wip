package main

import (
	"context"
	"fmt"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func writeEdit(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.EditPlan(ctx, op.Method, op.Edit)
	if err != nil {
		return planError(err)
	}
	if op.Method == "example.add" {
		return writePlan(op.JSON, result, fmt.Sprintln(result.ExampleID))
	}
	if op.Method == "criterion.add" || op.Method == "criterion.map" {
		return writePlan(op.JSON, result, fmt.Sprintln(result.CriterionID))
	}
	if op.Method == "requirement.add" {
		return writePlan(op.JSON, result, fmt.Sprintln(result.RequirementID))
	}
	if op.Method == "task.add" {
		return writePlan(op.JSON, result, fmt.Sprintln(result.TaskID))
	}
	return writePlan(op.JSON, result, fmt.Sprintf("%d pending\n", result.Revision))
}
