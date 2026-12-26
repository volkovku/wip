package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"golang.org/x/sys/unix"
)

func issueInput(input string) (rpc.Issue, error) {
	if rpc.IsIssueURL(input) {
		return rpc.Issue{Kind: "url", Value: input}, nil
	}
	if !strings.HasPrefix(input, "./") && !strings.HasPrefix(input, "../") && !strings.HasPrefix(input, "/") {
		return rpc.Issue{Kind: "prompt", Value: input}, nil
	}
	file, err := os.OpenFile(input, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return rpc.Issue{}, fmt.Errorf("open issue file: %s", terminalText(err.Error()))
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return rpc.Issue{}, fmt.Errorf("inspect issue file: %s", terminalText(err.Error()))
	}
	if !info.Mode().IsRegular() {
		return rpc.Issue{}, errors.New("issue file must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, rpc.MaxIssueBytes+1))
	if err != nil {
		return rpc.Issue{}, fmt.Errorf("read issue file: %s", terminalText(err.Error()))
	}
	if len(data) > rpc.MaxIssueBytes {
		return rpc.Issue{}, errors.New("issue file exceeds 1 MiB")
	}
	return rpc.Issue{Kind: "file", Value: string(data)}, nil
}
