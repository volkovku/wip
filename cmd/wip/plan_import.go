package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func planFileParams(op cli.Operation) (rpc.PlanImportParams, error) {
	var markdown string
	var err error
	if op.Stdin {
		markdown, err = readBoundedText(os.Stdin, "plan from standard input")
	} else {
		markdown, err = readText(op.PlanFile, "plan")
	}
	if err != nil {
		return rpc.PlanImportParams{}, localInputError{err}
	}
	if err := rpc.ValidateMarkdown(markdown); err != nil {
		return rpc.PlanImportParams{}, localInputError{err}
	}
	return rpc.PlanImportParams{SessionID: op.SessionID, Markdown: markdown}, nil
}

func planImport(op cli.Operation) error {
	params, err := planFileParams(op)
	if err != nil {
		return err
	}
	ctx, cancel := requestContext()
	defer cancel()
	result, err := bootstrap.ImportPlan(ctx, params)
	if err != nil {
		return planError(err)
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.Revision)
	return err
}
