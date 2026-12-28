package main_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDashboardTimeline(t *testing.T) {
	cmd, _ := sessionServer(t)
	var calls atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer trap.Close()
	run := func(args ...string) string { return output(t, cmd(args...)) }
	base := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc")) + "/dashboard/session/"
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", trap.URL, "--branch", "main", "--working-tree", "/missing"))
	url := base + id
	index := dashboardPage(t, strings.TrimSuffix(base, "session/"), 200, trap.URL, `<a href="/dashboard/session/`+id+`">`+id+`</a>`)
	if strings.Contains(index, trap.URL+"</a>") || strings.Contains(index, `href="`+trap.URL) {
		t.Fatal("issue URL is a link")
	}
	activity := dashboardPage(t, url+"/activity", 200, "Activity", trap.URL, id, "ader", "Open", `href="/dashboard/">Projects`, `href="/dashboard/session/`+id+`">Session`)
	if strings.Contains(activity, `href="`+trap.URL) || strings.Contains(activity, "Full plan") {
		t.Fatal("unexpected link on Activity")
	}
	dashboardPage(t, url+"/activity?view=steps", 200, "No steps")
	plan := url + "/plan"
	dashboardPage(t, plan, 404)
	dashboardPage(t, plan+"?revision=0", 400)
	dashboardPage(t, url+"/activity?task=invalid", 400)
	dashboardPage(t, base+"51a935b3-1f24-4832-92e4-712ce2504917/plan", 404)
	file := cmd("server-state").Dir + "/plan.md"
	const maxID = "9223372036854775807"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		run("plan-import", file, "--session-id", id)
	}
	write("# First\n## Task 3 Retire\n## Task " + maxID + " Keep\n![image](" + trap.URL + ")\n")
	run("plan-reject", "--session-id", id, "--revision", "1", "--reason", "<img src="+trap.URL+">")
	preview := func(revision string, parts ...string) {
		t.Helper()
		path := plan
		args := []string{"plan-preview", "--session-id", id}
		if revision != "" {
			path += "?revision=" + revision
			args = append(args, "--revision", revision)
		}
		if got := dashboardPage(t, path, 200, parts...); previewContent(t, originalPreview(t, got)) != previewContent(t, run(args...)) || strings.Contains(got, "<img") {
			t.Fatal("preview differs from CLI")
		}
	}
	preview("", "Approval rejected", "Requested changes", trap.URL)
	run("plan-approve", "--session-id", id, "--revision", "1")
	preview("1", "Approval approved")
	for _, outcome := range []string{"failed", "interrupted"} {
		step := strings.TrimSpace(run("task-start", "3", "--session-id", id, "--actor", "Ada"))
		run("step-finish", step, "--session-id", id, "--outcome", outcome)
	}
	run("step-start", trap.URL, "--session-id", id)
	write("# Second\n## Task " + maxID + " Keep\n")
	preview("1", "First", "Retire")
	if got := run("plan-export", "--session-id", id, "--revision", "1"); !strings.Contains(got, "# First\n") || !strings.Contains(got, "![image]("+trap.URL+")") {
		t.Fatal("historical export lost source content")
	}
	preview("", "Second", "Approval pending")
	dashboardPage(t, plan+"?revision=3", 404)
	dashboardPage(t, plan+"?revision=1&revision=2", 400)
	dashboardPage(t, url+"/activity?task=9223372036854775808", 400)
	dashboardPage(t, url+"/activity?task=3&task=4", 400)
	db, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO task_handoffs VALUES (1,?,?,'Old','[]','[]','[]','[]'),(2,?,?,'Grace',?,'["remaining"]','["decision"]','["unknown"]')`, id, maxID, id, maxID, `["<img src=`+trap.URL+`>"]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE steps SET started_at=1767225600000000, finished_at=CASE WHEN finished_at IS NOT NULL THEN 1767225600000000 END WHERE session_id=?", id); err != nil {
		t.Fatal(err)
	}
	body := dashboardPage(t, url, 200, "Grace", "remaining", "decision", "unknown", maxID, "Observed", "2026-01-01T00:00:00Z", trap.URL, "failed", "interrupted")
	dashboardPage(t, url+"/activity", 200, "Timeline", "Task started", "Step finished", "failed", "interrupted")
	if strings.Contains(body, "<img") || strings.Contains(body, "Old") {
		t.Fatal("unsafe or outdated handoff")
	}
	history := dashboardPage(t, url+"/activity?task=3", 200, "Task started", "Step finished", "Ada", "failed", "interrupted")
	_, history, _ = strings.Cut(history, `id="timeline"`)
	if strings.Contains(history, "Plan imported") || strings.Count(history, "Task started") != 2 || strings.Index(history, "failed") < strings.Index(history, "interrupted") {
		t.Fatal(history)
	}
	dashboardPage(t, url+"/activity?task="+maxID, 200, "No events")
	dashboardPage(t, url+"/activity?task=99", 200, "No events")
	dashboardPage(t, url+"/activity?view=commands&task=99", 200, "No recorded calls", "#99")
	dashboardPage(t, url+"/activity?view=steps&task=99", 200, "No steps")
	dashboardPage(t, url+"/activity", 200, "&lt;img src="+trap.URL+"&gt;")
	run("server-stop")
	if calls.Load() != 0 {
		t.Fatal("followed a supplied URL")
	}
}
