package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

var errTaskTestingStep = errors.New("testing_step_id is only valid for session checks")

func taskCheck(ctx context.Context, op cli.Operation) error {
	params, err := checkParams(op)
	if err != nil {
		return localInputError{err}
	}
	if params.Report.TestingStepID != 0 {
		return localInputError{errTaskTestingStep}
	}
	result, err := bootstrap.CheckTask(ctx, params)
	return writeCheck(op, result, err)
}

func checkParams(op cli.Operation) (rpc.CheckParams, error) {
	if op.Stdin {
		const limit = 8 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit+1))
		if err != nil {
			return rpc.CheckParams{}, err
		}
		if len(raw) > limit {
			return rpc.CheckParams{}, errors.New("report exceeds 8 MiB")
		}
		op.Check, err = rpc.ParseCheck(raw)
		if err != nil {
			return rpc.CheckParams{}, errors.New("invalid check report")
		}
	}
	if op.TaskID == nil && op.Check.CriterionID != 0 {
		return rpc.CheckParams{}, errors.New("criterion_id requires task-check")
	}
	return rpc.CheckParams{SessionID: op.SessionID, TaskID: op.TaskID, IfVersion: op.IfVersion, Report: op.Check}, nil
}

func writeCheck(op cli.Operation, result rpc.CheckResult, err error) error {
	if err != nil {
		var rejected *rpc.Error
		if errors.As(err, &rejected) {
			switch rejected.Code {
			case rpc.CodeStaleRevision:
				return errors.New("report revision does not match the current plan. Run wip plan-preview for the latest revision")
			case rpc.CodeInvalidParams:
				if rejected.Message == rpc.ErrUnknownCriterion.Error() {
					return rpc.ErrUnknownCriterion
				}
				if rejected.Message == rpc.ErrNoCheck.Error() {
					return rpc.ErrNoCheck
				}
			case rpc.CodeScopeClosed:
				if op.TaskID != nil {
					return stepError(err)
				}
			}
		}
		return planError(err)
	}
	var text strings.Builder
	if result.TaskID == nil {
		fmt.Fprint(&text, "Session · agent report saved · ")
	} else {
		fmt.Fprintf(&text, "Task #%d · agent report saved · ", *result.TaskID)
	}
	writeSummary(&text, result.CheckSummary)
	return writePlan(op.JSON, result, text.String())
}

func writeSummary(text *strings.Builder, summary rpc.CheckSummary) {
	if summary.CriterionID != 0 {
		fmt.Fprintf(text, "Criterion #%d · ", summary.CriterionID)
	}
	fmt.Fprintf(text, "%s · %s · %s · %s\n", cli.TerminalText(summary.Name), summary.Outcome, cli.TerminalText(summary.Reporter), summary.FinishedAt)
}

func writeReports(text *strings.Builder, reports []rpc.CheckSummary) {
	if len(reports) > 0 {
		fmt.Fprintln(text, "Agent reports")
	}
	for _, report := range reports {
		writeSummary(text, report)
	}
}
