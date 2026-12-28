package main_test

import (
	"fmt"
	"strings"
	"testing"
)

const reopenedApproval = `{"reporter":"Lin","revision":2,"decision":"approved","findings":[],"source_revision":"example-42","source_digest":"agent-supplied"}`

func TestTaskReopenCLI(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- suite\n## Task 1 First\n### Checks\n- focused\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("dependency-add", "2", "--requires", "1")
	c.run("plan-approve", "--revision", "2")
	report := strings.NewReplacer("failed", "passed", "Check the highlight and counter.", "focused", `"revision":1`, `"revision":2`).Replace(failedCheck)
	suite := strings.Replace(report, "focused", "suite", 1)
	c.run("task-check", "1", report)
	c.run("task-done", "1")
	c.run("session-verify", suite)

	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"version":6`) || !strings.Contains(got, `"status":"closed"`) {
		t.Fatal(got)
	}
	before := c.run("session-history", "--json")
	c.reject("version changed", "task-reopen", "1", "--reason", "retry", "--if-version", "5")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	attempts := make(chan string, 2)
	for range 2 {
		go func() {
			cmd := c.cmd("task-reopen", "1", "--session-id", c.id, "--reason", "Retry <input>", "--actor", "Ada", "--if-version", "6")
			out, err := cmd.CombinedOutput()
			attempts <- fmt.Sprintf("%v %s", err, out)
		}()
	}
	results := <-attempts + <-attempts
	if strings.Count(results, "reopened") != 1 || !strings.Contains(results, "version changed") {
		t.Fatal(results)
	}
	c.reject("already open", "task-reopen", "1", "--reason", "retry")
	c.reject("blocked", "task-start", "2")
	c.reject("blocked", "task-done", "2")
	if got := c.run("session-history", "1", "--json"); strings.Count(got, `"kind":"task-reopened"`) != 1 || !strings.Contains(got, "Ada") || !strings.Contains(got, `"kind":"task-completed"`) {
		t.Fatal(got)
	}
	output(t, c.cmd("server-stop"))
	endpoint := strings.TrimSpace(output(t, c.cmd("server-start")))
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+c.id, 200, "0 of 2 complete", "Blocked")
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+c.id+"/activity", 200, "Task reopened", "Retry &lt;input&gt;")
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"status":"open"`) || !strings.Contains(got, `"approval":"approved"`) || strings.Contains(got, `"outcome":"passed"`) {
		t.Fatal(got)
	}
	c.reject("missing", "task-done", "1")
	c.run("task-check", "1", report)
	c.run("task-done", "1")
	c.run("task-done", "2")
	c.run("session-verify", suite)
	c.run("session-review", reopenedApproval)
	c.run("task-reopen", "1", "--reason", "Retry after review")
	c.run("task-check", "1", report)
	c.run("task-done", "1")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"verify"`) {
		t.Fatal(got)
	}
	c.run("session-verify", suite)
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"review"`) {
		t.Fatal(got)
	}
	c.run("session-review", reopenedApproval)
	c.run("session-finish")
	before = c.run("session-history", "--json")
	c.reject("closed", "task-reopen", "1", "--reason", "retry")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
}

func TestPausedTaskReopen(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-pause", "--reason", "Wait")
	before := c.run("session-history", "--json")
	c.reject("paused", "task-reopen", "1", "--reason", "Repeat")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"completed":1,"total":1`) {
		t.Fatal(got)
	}
	c.run("session-resume")
	c.run("task-reopen", "1", "--reason", "Repeat")
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"status":"open"`) {
		t.Fatal(got)
	}
}
