package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestTaskList(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	failure(t, cmd("task-list", "--session-id", id), "no plan")
	file := cmd("server-state").Dir + "/plan.md"
	save := func(body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		run("plan-import", file, "--session-id", id)
	}
	const title = "# Link navigation\n"
	const first = "## Task 1 Find the selected link\n## Task 2 Resize the terminal\n"
	const work = "## Task 3 Preserve link selection across resize\n## Task 4 Clear hidden selections\n"
	const last = "## Task 5 Review the result\n"
	save(title + "## Implementation\n- [x] First\n- [x] Second\n- [ ] Third\n- [ ] Fourth\n- [ ] Fifth\n")
	save(title + first + work + last)
	run("plan-approve", "--session-id", id, "--revision", "2")
	const want = "#1 closed Find the selected link\n#2 closed Resize the terminal\n#3 open Preserve link selection across resize\n#4 open Clear hidden selections\n#5 open Review the result\n"
	for range 2 {
		if got := run("task-list", "--session-id", id); got != want {
			t.Fatal(got)
		}
		if got := run("session-next", "--session-id", id); got != "Link navigation · 2/5 tasks complete\nAgent · Start #3 Preserve link selection across resize\nDetails available via wip task-show 3 --session-id "+id+"\n" {
			t.Fatal(got)
		}
	}
	save(title + last + first + work)
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Owner · Approve revision 3") {
		t.Fatal(got)
	}
	run("plan-approve", "--session-id", id, "--revision", "3")
	run("step-start", "implementation", "--task-id", "4", "--session-id", id)
	run("server-stop")
	run("server-start")
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Start #5 Review the result") {
		t.Fatal(got)
	}
	run("task-start", "3", "--session-id", id, "--actor", "Ada")
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Ada · Continue #3") {
		t.Fatal(got)
	}
	run("server-stop")
}
