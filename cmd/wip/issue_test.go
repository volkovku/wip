package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestSessionIssueImports(t *testing.T) {
	cmd, db, scope := sessionServerWithScope(t)
	home := cmd("server-state").Dir
	dir := filepath.Join(home, "work")
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	const content = "  First line\r\nLast line \t\r\n"
	for _, path := range []string{"issue.md", "docs/issue.md", "../issue.md"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	var ids []string
	var before []string
	for _, tc := range []struct{ name, input, kind, value string }{
		{"session-start", "./issue.md", "file", content},
		{"start-session", "../issue.md", "file", content},
		{"session-start", filepath.Join(dir, "docs/issue.md"), "file", content},
		{"start-session", "docs/issue.md", "prompt", "docs/issue.md"},
		{"session-start", "issue.md", "prompt", "issue.md"},
		{"session-start", "HTTPS://invalid.example/issue", "url", "HTTPS://invalid.example/issue"},
		{"start-session", server.URL + "/ticket", "url", server.URL + "/ticket"},
	} {
		start := cmd(tc.name, "--project-id", "ader", "--issue", tc.input, "--branch", "feature", "--working-tree", "/missing")
		start.Dir = dir
		id := strings.TrimSpace(output(t, start))
		ids = append(ids, id)
		raw := output(t, cmd("session-status", "--session-id", id, "--json"))
		before = append(before, raw)
		var got struct{ Issue struct{ Kind, Value string } }
		if err := json.Unmarshal([]byte(raw), &got); err != nil || got.Issue.Kind != tc.kind || got.Issue.Value != tc.value {
			t.Errorf("%q: %s (%v)", tc.input, raw, err)
		}
	}
	checkSessionCounts(t, db, 1, len(ids), len(ids))
	output(t, cmd("server-stop"))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "issue.md"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	output(t, cmd("server-start"))
	testOwner(t, scope)
	for i, id := range ids {
		if raw := output(t, cmd("session-status", "--session-id", id, "--json")); raw != before[i] {
			t.Errorf("status changed after restart: %q", raw)
		}
	}
	checkSessionCounts(t, db, 1, len(ids), len(ids)*2)
	if calls.Load() != 0 {
		t.Errorf("external requests: %d", calls.Load())
	}
	output(t, cmd("server-stop"))
}

func TestSessionIssueBoundaries(t *testing.T) {
	cmd, db := sessionServer(t)
	home := cmd("server-state").Dir
	file := filepath.Join(home, "issue.md")
	start := func(path string) string {
		return output(t, cmd("session-start", "--project-id", "ader", "--issue", path, "--branch", "main", "--working-tree", "/missing"))
	}
	const max = 1 << 20
	value := "a" + strings.Repeat("\x00", max-1)
	if err := os.WriteFile(file, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(start(file))
	raw := output(t, cmd("session-status", "--session-id", id, "--json"))
	var got struct{ Issue struct{ Kind, Value string } }
	if err := json.Unmarshal([]byte(raw), &got); err != nil || got.Issue.Kind != "file" || got.Issue.Value != value {
		t.Fatalf("round trip: %d bytes, %v", len(got.Issue.Value), err)
	}
	reject := func(path, hint string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		bad := cmd("start-session", "--project-id", "ader", "--issue", path, "--branch", "main", "--working-tree", "/missing", "--json")
		bad = exec.CommandContext(ctx, bad.Path, bad.Args[1:]...)
		bad.Dir = home
		bad.Env = cmd("server-state").Env
		failure(t, bad, hint)
		checkSessionCounts(t, db, 1, 1, 1)
	}
	for _, tc := range []struct{ value, hint string }{{value + "b", "1 MiB"}, {"", "blank"}, {" \t\r\n", "blank"}, {"\xff", "UTF-8"}} {
		if err := os.WriteFile(file, []byte(tc.value), 0600); err != nil {
			t.Fatal(err)
		}
		reject(file, tc.hint)
	}
	reject("./missing", "issue")
	reject(home, "regular file")
	fifo := filepath.Join(home, "pipe")
	if err := unix.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	reject(fifo, "regular file")
	output(t, cmd("server-stop"))
}

func TestIssueFileDiagnostic(t *testing.T) {
	cmd, db := sessionServer(t)
	bad := cmd("session-start", "--project-id", "ader", "--issue", "./missing\x1b[2J\nfile", "--branch", "main", "--working-tree", "/missing", "--json")
	var diagnostics bytes.Buffer
	bad.Stderr = &diagnostics
	out, err := bad.Output()
	got := diagnostics.String()
	if err == nil || bad.ProcessState.ExitCode() != 1 || len(out) != 0 || strings.Count(got, "\n") != 1 || strings.Contains(got, "\x1b") || !strings.Contains(got, `./missing\x1b[2J\nfile`) || !strings.Contains(got, "open issue file") {
		t.Errorf("stdout %q, stderr %q: %v", out, got, err)
	}
	checkSessionCounts(t, db, 0, 0)
	output(t, cmd("server-stop"))
}
