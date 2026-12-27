package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
	"os"
)

func sessionList(ctx context.Context, op cli.Operation) error {
	rows, err := bootstrap.ListSessions(ctx, op.ProjectID)
	if err != nil {
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(rows)
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(os.Stdout, "%s\t%s\t%s\t%s\n", row.SessionID, cli.TerminalText(row.ProjectID), row.State, cli.TerminalText(row.Issue)); err != nil {
			return err
		}
	}
	return nil
}
