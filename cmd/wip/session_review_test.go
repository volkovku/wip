package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const approvalReport = `{"reporter":"Lin","revision":1,"decision":"approved","findings":[]}`
const changesReport = `{"reporter":"Ben","revision":1,"decision":"changes_requested","findings":["Fix <resize>","Add tests"]}`

func TestSessionReview(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-done", "1", "--session-id", id)
	for _, raw := range []string{"{", `{"reporter":"Lin","revision":1,"decision":"approved"}`, strings.Replace(changesReport, `"Fix <resize>","Add tests"`, "", 1), strings.Replace(changesReport, `"Add tests"`, "null", 1), approvalReport + approvalReport} {
		c := cmd("session-review", "-", "--session-id", id)
		c.Stdin = strings.NewReader(raw)
		failure(t, c, "invalid review report")
	}
	failure(t, cmd("session-review", strings.Replace(approvalReport, "1", "2", 1), "--session-id", id), "revision")
	if got := run("session-review", changesReport, "--session-id", id, "--json"); !strings.Contains(got, `"decision":"changes_requested"`) {
		t.Fatal(got)
	}
	for _, name := range []string{"session-next", "session-status"} {
		got := run(name, "--session-id", id)
		if !strings.Contains(strings.ToLower(got), "correct") || !strings.Contains(got, "Fix <resize>") {
			t.Fatal(got)
		}
	}
	url := strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc") + "/dashboard/session/" + id
	dashboardPage(t, url, 200, "Ben", "changes_requested", "Fix &lt;resize&gt;", "Add tests")
	cli := editorCLI{t, cmd, id}
	var history struct {
		Events []struct {
			ID int64 `json:"event_id"`
		} `json:"events"`
	}
	if err := json.Unmarshal([]byte(cli.run("session-history", "--json")), &history); err != nil {
		t.Fatal(err)
	}
	decision := history.Events[len(history.Events)-1].ID
	cli.run("correction-add", reviewBatch(decision))
	cli.run("correction-check", correctionPass(decision, 2, "second"))
	cli.run("correction-check", correctionPass(decision, 1, "first"))
	approve := cmd("session-review", "-", "--session-id", id)
	approve.Stdin = strings.NewReader(bindSnapshot(approvalReport, "B"))
	if got := output(t, approve); !strings.Contains(got, "approved") {
		t.Fatal(got)
	}
	if got := run("session-next", "--session-id", id, "--json"); !strings.Contains(got, `"action":"session-finish"`) {
		t.Fatal(got)
	}
	if got := run("session-history", "--session-id", id, "--json"); strings.Count(got, `"kind":"session-review"`) != 2 || !strings.Contains(got, `"decision":"approved"`) || !strings.Contains(got, `"decision":"changes_requested"`) {
		t.Fatal(got)
	}
	if got := run("session-history", "--session-id", id); !strings.Contains(got, "Fix <resize>") || !strings.Contains(got, "approved") {
		t.Fatal(got)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "2")
	if got := run("session-next", "--session-id", id, "--json"); !strings.Contains(got, `"action":"review"`) {
		t.Fatal(got)
	}
	failure(t, cmd("session-review", approvalReport, "--session-id", id), "revision")
	dashboardPage(t, url, 200, "No review recorded")
	dashboardPage(t, url+"/activity?view=commands", 200, "session-review", "rejected")
	run("server-stop")
}
