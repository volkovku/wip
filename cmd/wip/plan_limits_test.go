package main_test

import (
	"golang.org/x/sys/unix"
	"os"
	"strings"
	"testing"
)

func TestDiscardableDraftBoundary(t *testing.T) {
	t.Parallel()
	const small = "# Goal\n## Task 1 Resize"
	c := newEditor(t, small)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	path := c.cmd("server-state").Dir + "/input.md"
	c.run("plan-import", path)
	preview := c.run("plan-preview", "--json")
	if !strings.Contains(preview, `"approval":"pending"`) || !strings.Contains(preview, `"active_revision":1`) {
		t.Fatal(preview)
	}
	// The CLI includes the newline. A quoted UUID and the RPC wrapper
	// add 71 bytes. "discarded" adds two bytes in each of two places.
	const limit = 8 << 20
	remaining := limit - 71 - len(preview) - 4
	// HTML followed by JSON escaping writes each ampersand as \u0026amp;.
	candidate := small + strings.Repeat("&", remaining/10) + strings.Repeat("x", remaining%10)
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(candidate + "x")
	c.reject("8 MiB", "plan-validate", path)
	c.reject("8 MiB", "plan-import", path)
	if c.run("plan-preview", "--json") != preview {
		t.Fatal("oversized draft changed the plan")
	}
	write(candidate)
	c.run("plan-validate", path)
	if got := c.run("plan-import", path); got != "3\n" {
		t.Fatal(got)
	}
	c.run("plan-discard", "--revision", "3")
	if got := c.run("plan-preview", "--revision", "3", "--json"); len(got)+71 != limit || !strings.Contains(got, `"approval":"discarded"`) {
		t.Fatal(len(got))
	}
}

func TestPlanFiles(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")))
	dir := cmd("server-state").Dir
	file := dir + "/plan"
	prefix := "# Goal\r\n## Task 3 Three\r\n\t"
	content := prefix + strings.Repeat("é", (1<<20-len(prefix))/2) + strings.Repeat("x", len(prefix)%2)
	write := func(body string) {
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(content)
	if got := output(t, cmd("plan-import", "--session-id", id, "plan")); got != "1\n" {
		t.Fatal(got)
	}
	for _, item := range []struct{ body, hint string }{{content + "x", "1 MiB"}, {"\xff", "UTF-8"}, {" \t\r\n", "blank"}, {"# Goal\n## Task 1 \x1b", "control"}, {"# Goal\n## Task 1 \x00", "control"}, {"# Goal\n## Task 1 \u202e", "control"}} {
		write(item.body)
		for _, action := range []string{"plan-import", "plan-validate"} {
			failure(t, cmd(action, "--session-id", id, file, "--json"), item.hint)
		}
	}
	if err := unix.Mkfifo(dir+"/fifo", 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fifo", "."} {
		for _, action := range []string{"plan-import", "plan-validate"} {
			failure(t, cmd(action, "--session-id", id, name), "regular file")
		}
	}
	failure(t, cmd("plan-import", "--session-id", id, "absent"), "open plan file")
	output(t, cmd("server-stop"))
	for _, args := range [][]string{{"plan-approve", "--revision", "1"}, {"plan-reject", "--revision", "1", "--reason", "Changes"}, {"task-start", "3"}} {
		output(t, cmd(args[0], "--help"))
		failure(t, cmd(append(args, "--session-id", id, "--json")...), "wip server-start")
	}
	write(linkPlan)
	for _, view := range []string{"plan-import", "plan-validate", "plan-preview", "plan-export"} {
		output(t, cmd(view, "--help"))
		args := []string{view, "--session-id", id, "--json"}
		if view == "plan-import" || view == "plan-validate" {
			args = append(args, file)
		}
		failure(t, cmd(args...), "wip server-start")
	}
}
