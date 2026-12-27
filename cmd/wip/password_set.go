package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/password"
	"golang.org/x/sys/unix"
)

func passwordSet(op cli.Operation) error {
	fd := int(os.Stdin.Fd())
	state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	var data []byte
	if op.Stdin {
		if err == nil {
			return errors.New("use redirected input with --stdin")
		}
		if !errors.Is(err, unix.ENOTTY) {
			return terminalError
		}
		data, err = io.ReadAll(io.LimitReader(os.Stdin, password.MaxBytes+3))
		if err != nil {
			return errors.New("cannot read password")
		}
		if line, ok := bytes.CutSuffix(data, []byte("\n")); ok {
			data = bytes.TrimSuffix(line, []byte("\r"))
		}
	} else {
		if err != nil {
			return errors.New("use --stdin with redirected input")
		}
		data, err = promptPassword(fd, state)
		if err != nil {
			return err
		}
	}
	// The offline command runs alone. Ensure even a restrictive inherited mask
	// leaves newly created configuration directories usable by their owner.
	previousMask := unix.Umask(0077)
	defer unix.Umask(previousMask)
	if err := password.Set(data); err != nil {
		return err
	}
	if op.JSON {
		_, err = fmt.Fprintln(os.Stdout, `{"enabled":true}`)
	} else {
		_, err = fmt.Fprintln(os.Stdout, "Dashboard password set.\nRestart a running server to apply.")
	}
	return err
}
