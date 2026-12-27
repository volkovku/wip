package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestTaskBlockCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 3 Three\n## Task 4 Four"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-start", "3", "--session-id", id, "--actor", "Ada")
	got := run("task-block", "3", "--session-id", id, "--reason", "Wait <input>", "--if-version", "5", "--json")
	if !strings.Contains(got, `"task_id":3,"revision":1,"version":6`) {
		t.Fatal(got)
	}
	run("server-stop")
	endpoint := strings.TrimSpace(run("server-start"))
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id, 200, "Claimed by Ada", "Wait &lt;input&gt;", "1 blocked")
	for method, part := range map[string]string{"task-list": "blocked", "task-show": "Wait <input>", "session-next": "Start #4", "session-status": "1 blocked"} {
		args := []string{method, "--session-id", id}
		if method == "task-show" {
			args = append(args, "3")
		}
		if got := run(args...); !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	failure(t, cmd("task-unblock", "3", "--session-id", id, "--if-version", "5"), "wip task-show 3 --session-id "+id)
	run("task-unblock", "3", "--session-id", id, "--if-version", "6")
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Continue #3") {
		t.Fatal(got)
	}
	run("server-stop")
}
