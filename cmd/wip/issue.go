package main

import (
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
	value, err := readText(input, "issue")
	return rpc.Issue{Kind: "file", Value: value}, err
}

func readText(input, kind string) (string, error) {
	file, err := os.OpenFile(input, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("open %s file: %s", kind, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("inspect %s file: %s", kind, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s file must be a regular file", kind)
	}
	data, err := io.ReadAll(io.LimitReader(file, rpc.MaxIssueBytes+1))
	if err != nil {
		return "", fmt.Errorf("read %s file: %s", kind, err)
	}
	if len(data) > rpc.MaxIssueBytes {
		return "", fmt.Errorf("%s file exceeds 1 MiB", kind)
	}
	return string(data), nil
}
