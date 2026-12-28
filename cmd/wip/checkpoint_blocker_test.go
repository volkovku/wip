package main_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckpointBlocker(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Suite\n## Task 1 One\n## Task 2 Two")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "Ada")
	c.expectNext("continue")
	const reason = "Waiting for input"
	const hold = `"blocker":"Waiting for input"`
	const clear = `"next_action":"Continue"`
	report := func(previous int64, action string) string {
		return fmt.Sprintf(`{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},%s}`, previous, action)
	}
	first := c.reviewEvent("checkpoint-set", report(0, hold+`,"task_id":1,"task_snapshot":"/missing/one"`))
	check := func() {
		t.Helper()
		c.expectNext("blocked", reason, "checkpoint-set")
		for _, command := range []string{"session-next", "session-status"} {
			for _, args := range [][]string{{command}, {command, "--json"}} {
				if got := c.run(args...); !strings.Contains(got, reason) || !strings.Contains(got, "checkpoint-set") || !strings.Contains(got, "Session blocked") {
					t.Fatal(got)
				}
			}
		}
		if got := c.run("session-status", "--json"); !strings.Contains(got, `"stage":"blocked"`) {
			t.Fatal(got)
		}
		url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
		dashboardPage(t, url, 200, reason, "checkpoint-set", "Session blocked", `href="/dashboard/session/`+c.id+`/activity">Activity`)
		dashboardPage(t, url+"/activity", 200, "Checkpoint", reason)
	}
	check()
	before := c.run("session-history", "--json")
	c.reject(reason, "task-start", "2")
	c.reject("checkpoint-set", "task-done", "1")
	c.reject(reason, "session-finish")
	c.reject("stale checkpoint", "checkpoint-set", report(0, clear))
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("task-handoff", "1", `{"reporter":"Ada","done":[],"remaining":["Continue"],"decisions":[],"uncertainties":[]}`)
	c.run("session-pause")
	c.expectNext("session-resume")
	c.run("session-resume")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	check()
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"actor":"Ada","step_id":1`) || !strings.Contains(got, `"remaining":["Continue"]`) {
		t.Fatal(got)
	}
	c.run("task-block", "1", "--reason", "Manual")
	c.run("task-block", "2", "--reason", "Manual")
	c.run("session-pause")
	second := c.reviewEvent("checkpoint-set", report(first, clear))
	c.expectNext("session-resume")
	c.run("session-resume")
	c.expectNext("blocked", "Manual")
	c.run("task-unblock", "1")
	c.run("task-unblock", "2")
	c.expectNext("continue")
	c.run("task-done", "1")
	c.run("task-done", "2")
	c.run("session-verify", `{"reporter":"Ada","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}`)
	c.run("session-review", approvalReport)
	c.expectNext("session-finish")
	third := c.reviewEvent("checkpoint-set", report(second, hold))
	check()
	c.reject(reason, "session-finish")
	c.run("checkpoint-set", report(third, clear))
	c.expectNext("session-finish")
	c.run("session-finish")
	if got := c.run("session-history", "--json"); strings.Count(got, hold) != 2 {
		t.Fatal(got)
	}
}

func TestCheckpointBlockerRevision(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One\n## Task 2 Two")
	defer output(t, c.cmd("server-stop"))
	const hold = `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"Missing example"}`
	first := c.reviewEvent("checkpoint-set", hold)
	c.expectNext("approve")
	c.run("plan-approve", "--revision", "1")
	c.expectNext("blocked", "Missing example")
	c.run("task-add", "--summary", "Three")
	c.expectNext("blocked", "Missing example", `"draft":{"revision":2`)
	c.run("plan-approve", "--revision", "2")
	c.expectNext("start")
	c.run("task-done", "1")
	next := strings.NewReplacer(`"revision":1`, `"revision":2`, `"if_event_id":0`, fmt.Sprintf(`"if_event_id":%d`, first)).Replace(hold)
	second := c.reviewEvent("checkpoint-set", next)
	c.expectNext("blocked", "Missing example")
	c.run("checkpoint-set", strings.NewReplacer(`"if_event_id":`+fmt.Sprint(first), `"if_event_id":`+fmt.Sprint(second), `"blocker":"Missing example"`, `"next_action":"Review"`).Replace(next))
	c.expectNext("start")
}

func TestCheckpointClearancePreservesRestrictions(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One\n## Task 2 Two\n## Task 3 Three")
	defer output(t, c.cmd("server-stop"))
	c.run("dependency-add", "3", "--requires", "2")
	c.run("plan-approve", "--revision", "2")
	c.run("task-done", "1")
	request := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"revision":1`, `"revision":2`, 1))
	c.expectNext("task-review")
	const hold = `{"reporter":"Ada","revision":2,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"Waiting"}`
	first := c.reviewEvent("checkpoint-set", hold)
	c.expectNext("blocked", "Waiting")
	c.run("checkpoint-set", strings.NewReplacer(`"if_event_id":0`, fmt.Sprintf(`"if_event_id":%d`, first), `"blocker":"Waiting"`, `"next_action":"Review"`).Replace(hold))
	c.expectNext("task-review")
	c.reject("Pending review", "task-done", "2")
	c.run("task-review", "1", strings.Replace(reviewReply(request, "A", "approved", "[]"), `"revision":1`, `"revision":2`, 1))
	c.expectNext("start", `"task_id":2`)
	c.reject("task blocked", "task-start", "3")
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"unmet_prerequisites":[2]`) {
		t.Fatal(got)
	}
}
