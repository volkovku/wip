package main_test

import (
	"strings"
	"testing"
)

func TestDashboardSteps(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 3 First\n## Task 5 Second")
	defer output(t, c.cmd("server-stop"))
	base := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/"
	url := base + "session/" + c.id
	dashboardPage(t, url+"/activity?view=steps&view=commands", 400)
	dashboardPage(t, url+"/activity?view=steps", 200, "No steps", `aria-current="page">Steps`)
	c.run("plan-approve", "--revision", "1")
	c.run("step-start", "Whole session")
	c.run("step-start", "Only five", "--task-id", "5")
	live := dashboardStream(t, base+"events?session="+c.id)
	expect := func() {
		t.Helper()
		if msg := <-live; msg != "data: refresh" {
			t.Fatalf("missing live refresh: %q", msg)
		}
	}
	expect()
	c.run("step-start", "Only three", "--task-id", "3")
	expect()
	const filter = "/activity?task=3&view=steps"
	dashboardPage(t, url+filter, 200, "#3 Only three</strong> · open")
	c.run("step-finish", "3", "--outcome", "interrupted")
	expect()
	timeline := dashboardPage(t, url, 200, `href="/dashboard/session/`+c.id+`/activity">Activity`, "#3 Only three")
	if strings.Contains(timeline, "Whole session") || strings.Contains(timeline, `id="timeline"`) || strings.Contains(timeline, "nav-tabs") || strings.Contains(timeline, `id="task-filter"`) || strings.Contains(timeline, `id="page-size"`) || strings.Count(timeline, "Only three") != 1 {
		t.Error("unexpected standalone steps or missing task details")
	}
	for range 2 {
		steps := dashboardPage(t, url+filter, 200, `name="view" value="steps"`, `value="3" selected`, `view=commands&amp;task=3`)
		_, steps, _ = strings.Cut(steps, `id="timeline"`)
		for _, part := range []string{"#3 Only three</strong> · interrupted", "Task #3", "Started", "Observed"} {
			if !strings.Contains(steps, part) {
				t.Errorf("missing %q in filtered steps", part)
			}
		}
		if strings.Contains(steps, "Whole session") || strings.Contains(steps, "Only five") {
			t.Error("wrong task displayed")
		}
		dashboardPage(t, url+"/activity?view=commands&task=3", 200, `view=steps&amp;task=3`, `aria-current="page">Commands`)
	}
	dashboardPage(t, url+"/activity?view=steps&task=4", 200, "No steps")
	c.run("step-finish", "1", "--outcome", "succeeded")
	c.run("step-finish", "2", "--outcome", "failed")
	for _, id := range []string{"3", "5"} {
		c.run("task-done", id)
	}
	c.run("session-review", approvalReport)
	c.run("session-finish")
	before := dashboardPage(t, url+"/activity?view=commands", 200)
	all := dashboardPage(t, url+"/activity?view=steps&task=", 200, "Finished", `href="/dashboard/session/`+c.id+`">Session`, `href="/dashboard/">Projects`, "Whole session", "Only three", "Only five")
	_, all, _ = strings.Cut(all, `id="timeline"`)
	if !strings.Contains(all, "#1 Whole session</strong> · succeeded") || !strings.Contains(all, "#2 Only five</strong> · failed") || !strings.Contains(all, "#3 Only three</strong> · interrupted") {
		t.Fatal("missing session or task step")
	}
	if after := dashboardPage(t, url+"/activity?view=commands", 200); before != after {
		t.Error("browsing steps changed session data")
	}
}
