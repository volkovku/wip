package main

import (
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/password"
)

func passwordClear(op cli.Operation) error {
	if err := password.Clear(); err != nil {
		return err
	}
	var err error
	if op.JSON {
		_, err = fmt.Fprintln(os.Stdout, `{"enabled":false}`)
	} else {
		_, err = fmt.Fprintln(os.Stdout, "Dashboard password disabled.\nRestart a running server to apply.")
	}
	return err
}
