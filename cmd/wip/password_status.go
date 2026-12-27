package main

import (
	"fmt"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/password"
)

func passwordStatus(op cli.Operation) error {
	verifier, err := password.Load()
	if err != nil {
		return err
	}
	if op.JSON {
		_, err = fmt.Fprintf(os.Stdout, "{\"enabled\":%t}\n", verifier != nil)
	} else if verifier != nil {
		_, err = fmt.Fprintln(os.Stdout, "Dashboard password enabled.")
	} else {
		_, err = fmt.Fprintln(os.Stdout, "Dashboard password disabled.")
	}
	return err
}
