package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionStatus(ctx context.Context, op cli.Operation) error {
	status, err := bootstrap.SessionStatus(ctx, op.SessionID)
	if err != nil {
		var rejection *rpc.Error
		if errors.As(err, &rejection) && rejection.Code == -32001 {
			return errors.New("session not found. Check --session-id")
		}
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	var text strings.Builder
	fmt.Fprintln(&text, terminalText(status.Goal))
	fmt.Fprintln(&text, "State   ", status.State)
	fmt.Fprintln(&text, "Project ", terminalText(status.ProjectID))
	fmt.Fprintln(&text, "Branch  ", terminalText(status.Branch))
	fmt.Fprintln(&text, "Tree    ", terminalText(status.WorkingTree))
	fmt.Fprintln(&text, "Started ", status.StartedAt)
	if status.FinishedAt != nil {
		fmt.Fprintln(&text, "Finished", *status.FinishedAt)
	}
	_, err = fmt.Fprint(os.Stdout, text.String())
	return err
}

func terminalText(s string) string {
	var text strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			quoted := strconv.QuoteRune(r)
			text.WriteString(quoted[1 : len(quoted)-1])
		} else {
			text.WriteRune(r)
		}
	}
	return text.String()
}
