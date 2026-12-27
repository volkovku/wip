package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planImport(ctx context.Context, op cli.Operation) error {
	markdown, err := readText(op.PlanFile, "plan")
	if err != nil {
		return localInputError{err}
	}
	if err := rpc.ValidateMarkdown(markdown); err != nil {
		return localInputError{err}
	}
	result, err := bootstrap.ImportPlan(ctx, rpc.PlanImportParams{SessionID: op.SessionID, Markdown: markdown})
	if err != nil {
		return planError(err)
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.Revision)
	return err
}
