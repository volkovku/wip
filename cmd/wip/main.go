package main

import (
	"errors"
	"os"

	"github.com/volkovku/wip/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, func(cli.Operation) error {
		return errors.New("unavailable in this build")
	}))
}
