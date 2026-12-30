package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildCommand(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "compare-handoff")
	if out, err := exec.Command("go", "build", "-o", path, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return path
}

func checkCommand(t *testing.T, binary, left, right, diagnostic string) {
	t.Helper()
	var stderr strings.Builder
	cmd := exec.Command(binary, left, right)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if diagnostic == "" {
		if err != nil || string(out) != "Matched A=27 B=40\n" || stderr.Len() != 0 {
			t.Fatalf("expected success, got %v, stdout %.180q, stderr %.180q", err, out, stderr.String())
		}
		return
	}
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 ||
		stderr.Len() > 256 || !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("expected failure %q, got %v, stdout %.180q, stderr %.180q", diagnostic, err, out, stderr.String())
	}
}

func writeRows(t *testing.T, dir, phase string, rows []string) {
	t.Helper()
	var data string
	if len(rows) > 0 {
		data = strings.Join(rows, "\n") + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, phase+".jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func readRows(t *testing.T, dir, phase string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, phase+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func TestReplaySequence(t *testing.T) {
	binary := buildCommand(t)
	left, right := syntheticTrial(t), syntheticTrial(t)
	checkCommand(t, binary, left, right, "")
	for _, tc := range []struct {
		name, phase, diagnostic string
		both                    bool
		change                  func([]string) []string
	}{
		{"missing lookup", "A", "right A12 command", false, func(rows []string) []string { return append(rows[:11], rows[12:]...) }},
		{"both missing lookup", "A", "left A12 command", true, func(rows []string) []string { return append(rows[:11], rows[12:]...) }},
		{"exchange", "B", "right B4 command", false, func(rows []string) []string {
			rows[3], rows[4] = rows[4], rows[3]
			return rows
		}},
		{"duplicate", "A", "right A2 command", false, func(rows []string) []string { return append(rows[:1], rows...) }},
		{"truncated", "B", "right B40 command", false, func(rows []string) []string { return rows[:39] }},
		{"extra", "A", "right A28 command", false, func(rows []string) []string { return append(rows, rows[0]) }},
		{"argument", "A", "right A12 command", false, func(rows []string) []string {
			rows[11] = strings.Replace(rows[11], "task-show 3", "task-show 4", 1)
			return rows
		}},
		{"missing phase", "B", "right B1 file", false, nil},
		{"empty file", "A", "right A1 command", false, func(rows []string) []string { return nil }},
		{"changed reply", "B", "right B3 reply.draft", false, func(rows []string) []string {
			rows[2] = rows[1]
			return rows
		}},
		{"changed digest", "A", "right A1 live_digest", false, func(rows []string) []string {
			rows[0] = strings.Replace(rows[0], "2cbfaf4c20c7513d1df2526f07cd40d1a473289ed319b7b9eec5074a7f01b60c", strings.Repeat("b", 64), 1)
			return rows
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := syntheticTrial(t), syntheticTrial(t)
			if tc.change == nil {
				if err := os.Remove(filepath.Join(right, tc.phase+".jsonl")); err != nil {
					t.Fatal(err)
				}
			} else {
				writeRows(t, right, tc.phase, tc.change(readRows(t, right, tc.phase)))
				if tc.both {
					writeRows(t, left, tc.phase, tc.change(readRows(t, left, tc.phase)))
				}
			}
			checkCommand(t, binary, left, right, tc.diagnostic)
		})
	}
}
