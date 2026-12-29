package main_test

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const dashboardPlan = `# Preserve link selection across resize

## Requirement 1
Keep navigation local.

## Checks
- go test ./...

## Task 1 Find the selected link
Record its position in the spread.

## Task 2 Resize the terminal

## Task 3 Preserve link selection across resize
Select the second of two links with the same target.

### Requirement 2
Distinguish links with the same target.

### Examples
Select the second link, then resize the terminal.

### Criterion 1
The second link stays highlighted while visible.

### Checks
- Check the highlight and counter through the reader UI.

## Task 4 Clear hidden selections

## Task 5 Review the result
`

func originalPreview(t *testing.T, page string) string {
	t.Helper()
	before, controls, ok := strings.Cut(page, `<nav aria-label="Plan language">`)
	_, after, closed := strings.Cut(controls, "</nav>")
	if !ok || !closed || !strings.Contains(controls, "LibreTranslate") {
		t.Fatal("missing preview language controls")
	}
	// The dashboard adds controls and live progress to the original plan.
	return before + regexp.MustCompile(`<span data-progress="[0-9]+"[^>]*>[^<]+</span>`).ReplaceAllString(after, "")
}

func previewContent(t *testing.T, page string) string {
	t.Helper()
	// Compare the entire plan and title independently of its stylesheet.
	start, _, found := strings.Cut(page, "</title>")
	_, body, ok := strings.Cut(page, "<header>")
	if !found || !ok {
		t.Fatal("missing plan title or header")
	}
	return start + "</title><header>" + body
}

func dashboardPage(t *testing.T, url string, want int, parts ...string) string {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != want {
		t.Fatalf("%s: status %d, error %v", url, resp.StatusCode, err)
	}
	for _, part := range parts {
		if !strings.Contains(string(body), part) {
			t.Fatalf("missing %q in %s", part, body)
		}
	}
	return string(body)
}

func dashboardStream(t *testing.T, url string) chan string {
	t.Helper()
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != 200 {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	updates := make(chan string, 20)
	go func() {
		defer close(updates)
		lines := bufio.NewScanner(resp.Body)
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") {
				updates <- lines.Text()
			}
		}
	}()
	return updates
}

func TestDashboardSession(t *testing.T) {
	t.Parallel()
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return strings.TrimSpace(output(t, cmd(args...))) }
	base := strings.TrimSuffix(run("server-start"), "/rpc") + "/dashboard/"
	start := func(issue string) string {
		return run("session-start", "--project-id", "ader", "--issue", issue, "--branch", "main", "--working-tree", "/missing")
	}
	id := start("Original issue")
	other := start("Other issue")
	url := base + "session/" + id
	dashboardPage(t, base, 200, "/dashboard/session/"+id)
	dashboardPage(t, url, 200, `href="/dashboard/tabler.min.css"`, "container-fluid", `href="/dashboard/session/`+id+`/activity">Activity`, "Original issue", "0 of 0 complete", "Import a plan", "No check reports", "No review recorded", "/missing", "ader", id)
	dashboardPage(t, base+"session/"+other, 200, "Other issue")
	dashboardPage(t, base+"session/invalid", 400)
	dashboardPage(t, base+"session/51a935b3-1f24-4832-92e4-712ce2504917", 404)
	checkSessionCounts(t, db, 1, 2)
	live := dashboardStream(t, base+"events?session="+id)
	second := dashboardStream(t, base+"events?session="+other)
	index := dashboardStream(t, base+"events")
	expect := func(stream chan string) {
		t.Helper()
		select {
		case msg := <-stream:
			if msg != "data: refresh" {
				t.Fatalf("stream: %q", msg)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no refresh")
		}
	}
	quiet := func(stream chan string) {
		t.Helper()
		select {
		case msg := <-stream:
			t.Fatalf("unexpected stream: %q", msg)
		case <-time.After(100 * time.Millisecond):
		}
	}
	expect(live)
	expect(second)
	expect(index)
	file := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(file, []byte(dashboardPlan), 0600); err != nil {
		t.Fatal(err)
	}
	change := func(args ...string) {
		t.Helper()
		run(append(args, "--session-id", id)...)
		expect(live)
		expect(index)
	}
	change("plan-import", file)
	var requests atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer target.Close()
	marker := cmd("server-state").Dir + "/marker"
	missing := cmd("server-state").Dir + "/missing.log"
	report, err := json.Marshal(map[string]any{
		"reporter": "Ada", "revision": 1, "name": "go test ./...", "outcome": "failed",
		"started_at": "2026-12-27T09:00:00Z", "finished_at": "2026-12-27T09:00:08Z",
		"source_revision": "example-42", "source_digest": "agent-supplied",
		"command": "touch " + marker, "notes": "<script>alert(1)</script>",
		"evidence": []string{missing, target.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	change("task-check", "3", string(report))
	dashboardPage(t, url, 200, "No session check reports", "go test ./... · failed · Ada")
	change("session-verify", string(report))
	dashboardPage(t, url, 200, "go test ./... · failed · Ada", `title="2026-12-27T09:00:08Z"`, "No review recorded")
	dashboardPage(t, url+"/activity", 200, "example-42", "agent-supplied", "touch "+marker, "&lt;script&gt;alert(1)&lt;/script&gt;", missing, target.URL, "Task check", "Session verify")
	filtered := dashboardPage(t, url+"/activity?task=3", 200, "Task check", "example-42")
	if strings.Contains(filtered, "Session verify") || strings.Contains(filtered, "<script>alert") || strings.Contains(filtered, `href="`+target.URL) {
		t.Fatal(filtered)
	}
	if got := dashboardPage(t, url+"/activity?view=commands", 200, "task-check", "session-verify"); strings.Contains(got, missing) || strings.Contains(got, target.URL) {
		t.Fatal(got)
	}
	beforeStatus := run("session-status", "--session-id", id, "--json")
	beforeTask := run("task-show", "3", "--session-id", id, "--json")
	if err := os.WriteFile(missing, []byte("external change"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := run("session-status", "--session-id", id, "--json"); got != beforeStatus {
		t.Fatal(got)
	}
	if got := run("task-show", "3", "--session-id", id, "--json"); got != beforeTask {
		t.Fatal(got)
	}
	if got := dashboardPage(t, url+"/activity?task=3", 200); got != filtered {
		t.Fatal(got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) || requests.Load() != 0 {
		t.Fatal(err, requests.Load())
	}
	dashboardPage(t, url, 200, "0 of 5 complete", "Approve revision 1", "Plan 1 pending", "Find the selected link", "Distinguish links", "Keep navigation local", "Select the second link, then resize", "The second link stays highlighted", "Check the highlight and counter")
	change("plan-reject", "--revision", "1", "--reason", "Revisit")
	dashboardPage(t, url, 200, "Plan 1 rejected", "Revisit")
	write, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := write.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	seed("CREATE TRIGGER stop_event BEFORE INSERT ON events WHEN NEW.kind='plan-approved' BEGIN SELECT RAISE(ABORT,'failed'); END")
	failure(t, cmd("plan-approve", "--session-id", id, "--revision", "1"), "server rejected RPC request")
	seed("DROP TRIGGER stop_event")
	seed("CREATE TRIGGER stop_check BEFORE INSERT ON events WHEN NEW.kind='task-check' BEGIN SELECT RAISE(ABORT,'failed'); END")
	failure(t, cmd("task-check", "3", string(report), "--session-id", id), "server rejected RPC request")
	seed("DROP TRIGGER stop_check")
	failure(t, cmd("task-start", "3", "--session-id", id), "approval")
	run("session-status", "--session-id", id)
	quiet(live)
	quiet(index)
	dashboardPage(t, url, 200, "Plan 1 rejected")
	change("plan-approve", "--revision", "1")
	dashboardPage(t, url, 200, "Start #1", "Plan 1 approved")
	change("task-start", "3", "--actor", "Ada")
	dashboardPage(t, url, 200, "0 of 5 complete", "Continue #3", "Ada", "Active", "implementation")
	change("step-start", "Review")
	dashboardPage(t, url, 200, "Review")
	change("step-finish", "3", "--outcome", "interrupted")
	dashboardPage(t, url, 200, "0 of 5 complete", "Start #1", "interrupted", "Observed")
	quiet(second)
	if strings.Contains(dashboardPage(t, base+"session/"+other, 200), "Ada") {
		t.Fatal("another session's claim")
	}
	change("task-start", "3", "--actor", "Ada")
	seed("INSERT INTO task_blocks VALUES (?,3,'Manual')", id)
	seed("INSERT INTO task_dependencies VALUES (?,1,3,4)", id)
	seed("INSERT INTO session_pauses VALUES (?,?)", id, "Wait")
	dashboardPage(t, url, 200, "Paused", "Wait", "1 blocked", "Manual", "Requires #4", "Ada")
	seed("DELETE FROM session_pauses")
	seed("INSERT INTO task_blocks SELECT session_id,task_id,'Manual' FROM tasks WHERE session_id=? AND task_id<>3", id)
	dashboardPage(t, url, 200, "5 blocked", "Blocked")
	seed("UPDATE tasks SET state='closed' WHERE session_id=?", id)
	dashboardPage(t, url, 200, "5 of 5 complete", "Run the final session checks")
	change("session-verify", strings.Replace(string(report), "failed", "passed", 1))
	dashboardPage(t, url, 200, "Review the completed work", "go test ./... · passed · Ada")
	change("session-verify", strings.Replace(string(report), "failed", "invalidated", 1))
	dashboardPage(t, url, 200, "Run the final session checks", "go test ./... · invalidated · Ada")
	if err := os.WriteFile(file, []byte(strings.Replace(dashboardPlan, "## Checks\n- go test ./...\n", "", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	change("plan-import", file)
	change("plan-approve", "--revision", "2")
	dashboardPage(t, url, 200, "0 of 5 complete", "5 blocked", "Requires #4")
	dashboardPage(t, url+"/activity", 200, "Task reopened")
	seed("UPDATE tasks SET state='closed' WHERE session_id=?", id)
	dashboardPage(t, url, 200, "Review the completed work", "No session check reports")
	dashboardPage(t, url+"/activity", 200, "example-42")
	seed("UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?", id)
	dashboardPage(t, url, 200, "Session finished", "Finished")
	run("server-stop")
	base = strings.TrimSuffix(run("server-start"), "/rpc") + "/dashboard/"
	dashboardPage(t, base+"session/"+id, 200, "Session finished", `href="/dashboard/session/`+id+`/activity">Activity`)
	dashboardPage(t, base+"session/"+id+"/activity", 200, "Finished", "example-42", "Task check", "Session verify")
	if _, err := os.Stat(marker); !os.IsNotExist(err) || requests.Load() != 0 {
		t.Fatal(err, requests.Load())
	}
	run("server-stop")
}
