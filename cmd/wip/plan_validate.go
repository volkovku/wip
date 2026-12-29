package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planValidate(op cli.Operation) error {
	params := rpc.PlanValidationParams{SessionID: op.SessionID}
	if op.PlanFile != "" || op.Stdin {
		file, err := planFileParams(op)
		if err != nil {
			return err
		}
		params.Markdown = &file.Markdown
	}
	ctx, cancel := requestContext()
	defer cancel()
	result, err := bootstrap.ValidatePlan(ctx, params)
	if err != nil {
		var rejection *rpc.Error
		if errors.As(err, &rejection) {
			return errors.New(rejection.Message)
		}
		return planError(err)
	}
	return writePlan(op.JSON, result, validationText(result))
}

func validationText(result rpc.PlanValidation) string {
	var out strings.Builder
	if result.Revision > 0 {
		fmt.Fprintf(&out, "Revision %d (%s)\n", result.Revision, result.Approval)
		if result.ActiveRevision > 0 {
			fmt.Fprintf(&out, "Approved base: %d\n", result.ActiveRevision)
		}
		if len(result.Tasks) == 0 {
			out.WriteString("Tasks: none\n")
		}
	}
	if len(result.Answers) > 0 {
		out.WriteString("Answers submitted. Prepare a new revision.\n")
	} else if result.Status == "questions" {
		out.WriteString("Questions for the owner. Publish a new plan before approval.\n")
	} else if result.Status == "ready" && result.Approval == "approved" {
		out.WriteString("Ready\n")
	} else if result.Status == "ready" {
		out.WriteString("Ready for approval\n")
	} else if result.Revision > 0 {
		out.WriteString("Unresolved criteria\n")
	} else {
		out.WriteString("Importable with unresolved criteria\n")
	}
	writeQuestions(&out, result.Questions)
	writeAnswers(&out, result.Answers)
	if len(result.SessionChecks) == 0 {
		out.WriteString("Session checks: none\n")
	} else {
		out.WriteString("Session checks:\n")
		for _, check := range result.SessionChecks {
			fmt.Fprintf(&out, "  - %s\n", check)
		}
	}
	for _, task := range result.Tasks {
		fmt.Fprintf(&out, "Task %d %s\n", task.TaskID, task.Summary)
		if result.Revision > 0 {
			out.WriteString("  Requires:")
			if len(task.Requires) == 0 {
				out.WriteString(" none")
			}
			for _, id := range task.Requires {
				fmt.Fprintf(&out, " %d", id)
			}
			out.WriteByte('\n')
		}
		if len(task.Criteria) == 0 {
			out.WriteString("  Criteria: none\n")
		}
		for _, criterion := range task.Criteria {
			fmt.Fprintf(&out, "  Criterion %d: %s\n", criterion.ID, criterion.Text)
		}
		if len(task.Checks) == 0 {
			out.WriteString("  Checks: none\n")
		}
		for _, check := range task.Checks {
			fmt.Fprintf(&out, "  Check: %s\n", check)
		}
	}
	if result.Unmapped != "" {
		fmt.Fprintf(&out, "Unmapped criteria:\n%s\n", result.Unmapped)
		for _, entry := range result.UnmappedItems {
			fmt.Fprintf(&out, "%d. %s\n", entry.Item, entry.Text)
		}
		fmt.Fprintln(&out, result.Diagnostic)
	}
	return out.String()
}
