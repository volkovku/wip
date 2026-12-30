package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReplayPartialOutput(t *testing.T) {
	dir := syntheticTrial(t)
	for _, tc := range []struct {
		name, diagnostic string
		rows             int
	}{
		{"partial", "left B3 file", 2},
		{"complete prefix", "left B41 file", 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr strings.Builder
			open := func(path string) (io.ReadCloser, error) {
				if filepath.Base(path) != "B.jsonl" {
					return os.Open(path)
				}
				rows := readRows(t, dir, "B")
				prefix := strings.Join(rows[:tc.rows], "\n") + "\n"
				return io.NopCloser(io.MultiReader(strings.NewReader(prefix), iotest.ErrReader(io.ErrUnexpectedEOF))), nil
			}
			code := run([]string{dir, dir}, &out, &stderr, open)
			if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.diagnostic) || stderr.Len() > 256 {
				t.Fatalf("exit %d, stdout %.180q, stderr %.180q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestReplayFailure(t *testing.T) {
	binary := buildCommand(t)
	dir := syntheticTrial(t)
	rows := readRows(t, dir, "B")
	rows[39] = strings.TrimSuffix(rows[39], "}")
	writeRows(t, dir, "B", rows)
	checkCommand(t, binary, dir, dir, "left B40 row")
	dir = syntheticTrial(t)
	rows = readRows(t, dir, "A")
	rows[11] = strings.Replace(rows[11], `"details":"Append Page 3.`, `"details":"`+strings.Repeat("X", 1<<20), 1)
	writeRows(t, dir, "A", rows)
	checkCommand(t, binary, dir, dir, "left A12 reply.details")
	left, right := syntheticTrial(t), syntheticTrial(t)
	rows = readRows(t, right, "B")
	rows[39] = strings.Replace(rows[39], `"events":[`, `"`+strings.Repeat("X", 1<<20)+`":true,"events":[`, 1)
	writeRows(t, right, "B", rows)
	checkCommand(t, binary, left, right, "right B40 reply")
}
