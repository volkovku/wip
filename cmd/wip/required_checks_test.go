package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestRequiredChecksAddList(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Build\n- go  test\n- go test\n## Task 1 Resize\n## Task 2 Export")
	defer output(t, c.cmd("server-stop"))
	c.run("check-add", " Go\ttest ./... ")
	c.run("check-add", "Go test ./...", "--task-id", "1")
	before := c.run("session-history", "--json")
	for _, tc := range []struct {
		scope       string
		task        int64
		args, names []string
	}{
		{"session", 0, nil, []string{"Build", "go test", "Go test ./..."}},
		{"task", 1, []string{"--task-id", "1"}, []string{"Go test ./..."}},
		{"task", 2, []string{"--task-id", "2"}, []string{}},
	} {
		raw := c.run(append([]string{"check-list", "--json"}, tc.args...)...)
		var list rpc.PlanList
		if err := json.Unmarshal([]byte(raw), &list); err != nil || list.SessionID != c.id || list.Scope != tc.scope || list.TaskID != tc.task || list.Revision != 3 || list.Checks == nil || !slices.Equal(*list.Checks, tc.names) {
			t.Fatal(raw, err)
		}
	}
	if got := c.run("check-list", "--task-id", "1"); got != "Task #1 checks · revision 3\nGo test ./...\n" {
		t.Fatal(got)
	}
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"session_checks":"- Build\n- go  test\n- go test\n- Go test ./..."`) || !strings.Contains(got, `"checks":"- Go test ./..."`) {
		t.Fatal(got)
	}
	if after := c.run("session-history", "--json"); before != after || !strings.Contains(after, `"kind":"check-added"`) || strings.Contains(after, "check_report") {
		t.Fatal(after)
	}
}

func TestRequiredChecksEditDelete(t *testing.T) {
	const source = `# Goal
## Checks
- Keep
  * first
  * second
- Go test
- Ship
- Go   test
## Task 1 Resize
### Examples
Preserve
### Checks
1. Go test
2. Go test
## Task 2 Export`
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	before := c.run("session-history", "--json")
	c.reject("already exists", "check-add", "Go\ttest")
	c.reject("already exists", "check-edit", "Ship", "--new-name", "  Go test")
	c.reject("check not found", "check-delete", "go test")
	c.reject("check not found", "check-edit", "Go test", "--new-name", "Other", "--task-id", "2")
	c.reject("task not found", "check-list", "--task-id", "3")
	c.reject("task not found", "check-add", "New", "--task-id", "3")
	for _, args := range [][]string{{"check-edit", "Ship", "--new-name", " "}, {"check-delete", " "}} {
		cmd := c.cmd(append(args, "--session-id", c.id)...)
		if out, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 2 || len(out) != 0 {
			t.Fatal(args, string(out), err)
		}
	}
	if after := c.run("session-history", "--json"); before != after {
		t.Fatal(after)
	}
	var requests atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer trap.Close()
	c.run("check-add", "go test")
	c.run("check-edit", " Go\ttest ", "--new-name", "Review <tag> "+trap.URL+"/?a=1&b=2")
	c.run("check-delete", "Go test", "--task-id", "1")
	expected := strings.ReplaceAll(`# Goal

## Checks
- Keep
  * first
  * second
- Review <tag> http://example.invalid/?a=1&b=2
- Ship
- go test

## Task 1 Resize

### Examples
Preserve

## Task 2 Export
`, "http://example.invalid", trap.URL)
	md := c.run("plan-export")
	if !strings.HasSuffix(md, expected) {
		t.Fatal(md)
	}
	if got := c.run("plan-preview"); !strings.Contains(got, "Review &lt;tag&gt; "+trap.URL+"/?a=1&amp;b=2") || strings.Contains(got, "Go test") {
		t.Fatal(got)
	}
	path := c.cmd("server-state").Dir + "/export.md"
	if err := os.WriteFile(path, []byte(md), 0600); err != nil {
		t.Fatal(err)
	}
	c.run("plan-import", path)
	if got := c.run("check-list"); got != "Session checks · revision 5\nKeep * first * second\nReview <tag> "+trap.URL+"/?a=1&b=2\nShip\ngo test\n" {
		t.Fatal(got)
	}
	if got := c.run("check-list", "--task-id", "1", "--json"); !strings.Contains(got, `"checks":[]`) {
		t.Fatal(got)
	}
	c.run("check-delete", "Keep * first * second")
	c.run("check-delete", "Ship")
	c.run("check-delete", "go test")
	c.run("check-delete", "Review <tag> "+trap.URL+"/?a=1&b=2")
	if got := c.run("plan-export"); strings.Contains(got, "Checks") || !strings.Contains(got, "### Examples\nPreserve") {
		t.Fatal(got)
	}
	log := c.run("session-history", "--commands", "--json")
	if requests.Load() != 0 || strings.Contains(log, trap.URL) || !strings.Contains(log, `"command":"check-edit"`) || !strings.Contains(log, `"origin":"client"`) {
		t.Fatal(log)
	}
}

func TestRequiredChecksEvidence(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("check-add", "go test ./ui", "--task-id", "1")
	c.run("check-add", "go test ./...")
	c.run("plan-approve", "--revision", "3")
	c.expectNext("start", `"task_id":1`)
	c.reviewEvent("checkpoint-set", `{"reporter":"Ada","revision":3,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/B","verified_digest":"B","check_refs":[],"environment":{},"next_action":"Run checks"}`)
	report := func(name, digest, outcome string) string {
		return strings.NewReplacer("go test ./ui", name, `"revision":1`, `"revision":3`, `"source_digest":"A"`, `"source_digest":"`+digest+`"`, "passed", outcome).Replace(earlyPass)
	}
	c.run("session-verify", report("go test ./ui", "B", "passed"))
	c.reject("go test ./ui", "task-done", "1")
	c.run("task-check", "1", report("go test ./ui", "B", "failed"))
	c.run("task-check", "1", report("go test ./ui", "A", "passed"))
	c.reject("failed", "task-done", "1")
	c.run("task-check", "1", report("go test ./...", "B", "passed"))
	c.run("task-check", "1", report("go test ./ui", "B", "passed"))
	c.run("task-done", "1")
	review := bindSnapshot(strings.Replace(approvalReport, `"revision":1`, `"revision":3`, 1), "B")
	pending := func() {
		t.Helper()
		c.expectNext("verify")
		c.reject("checks", "session-review", review)
		c.reject("checks", "session-finish")
	}
	pending()
	c.run("session-verify", report("go test ./...", "B", "failed"))
	c.run("session-verify", report("go test ./...", "A", "passed"))
	pending()
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	pending()
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"status":"closed"`) || !strings.Contains(got, `"checks":"- go test ./ui"`) || !strings.Contains(got, `"name":"go test ./ui","outcome":"passed"`) {
		t.Fatal(got)
	}
	dashboardPage(t, url, 200, "go test ./ui · passed · Ada", "go test ./... · failed · Ada", "Run the final session checks")
	if history := c.run("session-history", "--json"); !strings.Contains(history, `"source_digest":"A"`) || strings.Count(history, `"outcome":"failed"`) < 2 {
		t.Fatal(history)
	}
	c.run("session-verify", report("go test ./...", "B", "passed"))
	c.expectNext("review")
	c.run("session-review", review)
	c.expectNext("session-finish")
	c.run("session-finish")
	c.expectNext("finished")
}

func TestRequiredChecksDraft(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n### Checks\n- go test ./ui\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	c.run("task-done", "2")
	before := c.run("task-show", "1", "--json")
	c.run("check-edit", "go test ./ui", "--new-name", "Resize", "--task-id", "1")
	c.run("plan-reject", "--revision", "2", "--reason", "Clarify focus")
	if got := c.run("check-list", "--task-id", "1", "--json"); !strings.Contains(got, `"checks":["Resize"]`) || !strings.Contains(got, `"active_revision":1`) || !strings.Contains(got, `"approval":"rejected"`) {
		t.Fatal(got)
	}
	if got := c.run("task-show", "1", "--json"); got != before || !strings.Contains(got, `"outcome":"passed"`) {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "2")
	if got := c.run("task-list"); got != "#1 open First\n#2 closed Second\n" {
		t.Fatal(got)
	}
	c.reject("Resize", "task-done", "1")
	c.run("task-check", "1", strings.NewReplacer("go test ./ui", "Resize", `"revision":1`, `"revision":2`).Replace(earlyPass))
	c.run("task-done", "1")
	c.run("check-add", "Suite")
	c.run("plan-approve", "--revision", "3")
	if got := c.run("task-list"); got != "#1 open First\n#2 open Second\n" {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"task-reopened"`) != 3 || !strings.Contains(got, `"kind":"check-edited"`) || !strings.Contains(got, `"name":"go test ./ui"`) {
		t.Fatal(got)
	}
}
