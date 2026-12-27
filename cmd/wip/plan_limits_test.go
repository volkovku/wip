package main_test

import (
	"golang.org/x/sys/unix"
	"os"
	"strings"
	"testing"
)

func TestPlanFiles(t *testing.T) {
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
