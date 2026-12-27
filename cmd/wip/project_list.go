package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
	"os"
)

func projectList(ctx context.Context, op cli.Operation) error {
	rows, err := bootstrap.ListProjects(ctx)
	if err != nil {
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(rows)
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(os.Stdout, "%s\t%d\n", cli.TerminalText(row.ProjectID), row.Sessions); err != nil {
			return err
		}
	}
	return nil
}
