package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planShow(ctx context.Context, op cli.Operation) error {
	result, err := bootstrap.PlanScope(ctx, rpc.PlanSelector{SessionID: op.SessionID, Revision: op.Revision})
	if err != nil {
		return planError(err)
	}
	return writePlan(op.JSON, result, scopeText(result))
}

func scopeText(result rpc.PlanScope) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Revision %d (%s)\n", result.Revision, result.Approval)
	if result.Draft != nil {
		fmt.Fprintf(&out, "Draft %d (%s)\n", result.Draft.Revision, result.Draft.Approval)
	}
	if result.ActiveRevision > 0 {
		fmt.Fprintf(&out, "Active revision %d\n", result.ActiveRevision)
	}
	fmt.Fprintln(&out, result.Goal)
	if result.Description != "" {
		fmt.Fprintln(&out, result.Description)
	}
	for _, rule := range result.SharedRequirements {
		fmt.Fprintf(&out, "Requirement %d: %s\n", rule.ID, rule.Text)
	}
	writeQuestions(&out, result.Questions)
	writeAnswers(&out, result.Answers)
	if len(result.SessionChecks) > 0 {
		out.WriteString("Session checks:\n")
		for _, name := range result.SessionChecks {
			fmt.Fprintf(&out, "  - %s\n", name)
		}
	}
	return out.String()
}

func writeQuestions(out *strings.Builder, questions []rpc.Question) {
	for _, q := range questions {
		fmt.Fprintf(out, "Question %d: %s\n", q.ID, q.Prompt)
		for _, option := range q.Options {
			fmt.Fprintf(out, "  %d. %s", option.ID, option.Label)
			if option.ID == q.Recommended {
				out.WriteString(" (Recommended)")
			}
			out.WriteByte('\n')
		}
	}
}

func writeAnswers(out io.Writer, answers []rpc.Answer) {
	for _, a := range answers {
		if a.OptionID == 0 {
			fmt.Fprintf(out, "Question %d: Other %s\n", a.QuestionID, a.Text)
		} else {
			fmt.Fprintf(out, "Question %d: %d. %s\n", a.QuestionID, a.OptionID, a.Label)
		}
	}
}
