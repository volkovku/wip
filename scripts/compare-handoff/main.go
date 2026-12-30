// Command compare-handoff compares two private WIP-69 replay directories.
package main

import (
	"fmt"
	"io"
	"os"
)

type opener func(string) (io.ReadCloser, error)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, func(path string) (io.ReadCloser, error) {
		return os.Open(path)
	}))
}

func run(args []string, out, stderr io.Writer, open opener) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: compare-handoff LEFT_TRIAL RIGHT_TRIAL")
		return 2
	}
	if err := compare(args[0], args[1], open); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintf(out, "Matched A=%d B=%d\n", len(schedule[0].commands), len(schedule[1].commands)); err != nil {
		return 1
	}
	return 0
}
