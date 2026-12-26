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

func sessionStart(ctx context.Context, op cli.Operation) error {
	issue, err := issueInput(op.Issue)
	if err != nil {
		return err
	}
	params := rpc.StartParams{
		ProjectID:   op.ProjectID,
		Issue:       issue,
		Branch:      op.Branch,
		WorkingTree: op.WorkingTree,
	}
	result, err := bootstrap.StartSession(ctx, params)
	if err != nil {
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err = fmt.Fprintln(os.Stdout, result.SessionID)
	return err
}
