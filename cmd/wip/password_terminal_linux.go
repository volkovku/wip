package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/volkovku/wip/internal/password"
	"golang.org/x/sys/unix"
)

var terminalError = errors.New("cannot read dashboard password from terminal")

func promptPassword(fd int, original *unix.Termios) (value []byte, err error) {
	// A closed diagnostics pipe must not bypass restoration or terminate
	// the CLI while it reports a prompt failure.
	signal.Ignore(syscall.SIGPIPE)
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(interrupted)

	// Canonical input silently truncates long lines on Linux. Keep both
	// prompts in one hidden session so queued input cannot echo between them.
	hidden := *original
	hidden.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	hidden.Iflag &^= unix.IXON | unix.IXOFF | unix.ISTRIP | unix.INLCR | unix.IGNCR
	hidden.Iflag |= unix.ICRNL
	hidden.Cc[unix.VMIN] = 0
	hidden.Cc[unix.VTIME] = 1
	if unix.IoctlSetTermios(fd, unix.TCSETS, &hidden) != nil {
		return nil, terminalError
	}
	defer func() {
		if unix.IoctlSetTermios(fd, unix.TCSETSF, original) != nil {
			value, err = nil, errors.New("cannot restore terminal settings")
		}
	}()
	first, err := readHidden(fd, interrupted, "New dashboard password:")
	if err != nil {
		return nil, err
	}
	second, err := readHidden(fd, interrupted, "Confirm password:")
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(first, second) {
		return nil, errors.New("passwords do not match")
	}
	return first, nil
}

func readHidden(fd int, interrupted <-chan os.Signal, prompt string) (value []byte, err error) {
	if _, err := fmt.Fprint(os.Stderr, prompt); err != nil {
		return nil, terminalError
	}
	defer func() {
		if _, writeErr := fmt.Fprintln(os.Stderr); writeErr != nil {
			value, err = nil, terminalError
		}
	}()
	data := make([]byte, 0, password.MaxBytes+1)
	var b [1]byte
	for {
		select {
		case <-interrupted:
			return nil, errors.New("password entry cancelled")
		default:
		}
		n, err := unix.Read(fd, b[:])
		if err == unix.EINTR || n == 0 && err == nil {
			continue
		}
		if err != nil {
			return nil, terminalError
		}
		switch b[0] {
		case '\n':
			return data, nil
		case 3, 4:
			return nil, errors.New("password entry cancelled")
		}
		if len(data) > password.MaxBytes {
			continue
		}
		data = append(data, b[0])
	}
}
