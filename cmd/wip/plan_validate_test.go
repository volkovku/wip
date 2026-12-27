package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanValidateChecklist(t *testing.T) {
	var requests atomic.Int64
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer trap.Close()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	path := c.cmd("server-state").Dir + "/plan.md"
	source := "# Goal\n## Acceptance criteria\n- Task 2: Visible\n- Unknown owner\n## Implementation\n- [x] Prepare\n- [ ] Resize\n  - Run go test ./...\n  - Check: focused\n  - See " + trap.URL
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(source)
	want := `Importable with unresolved criteria
Session checks: none
Task 1 Prepare
  Criteria: none
  Checks: none
Task 2 Resize
  Criterion 1: Visible
  Check: focused
Unmapped criteria:
- Unknown owner
Ask for explicit task IDs, then edit the export and reimport before approval.
`
	if got := c.run("plan-validate", "plan.md"); got != want {
		t.Fatal(got)
	}
	if got := c.run("plan-validate", path, "--json"); got != `{"session_id":"`+c.id+`","project_id":"editor","status":"unresolved","tasks":[{"task_id":1,"summary":"Prepare","criteria":[],"checks":[]},{"task_id":2,"summary":"Resize","criteria":[{"id":1,"text":"Visible"}],"checks":["focused"]}],"session_checks":[],"unmapped":"- Unknown owner","diagnostic":"Ask for explicit task IDs, then edit the export and reimport before approval."}`+"\n" {
		t.Fatal(got)
	}
	ready := strings.Replace(source, "- Unknown owner", "## Checks\n- go test ./...", 1)
	write(ready)
	if got := c.run("plan-validate", path); !strings.HasPrefix(got, "Ready for approval\nSession checks:\n  - go test ./...\n") || strings.Contains(got, "Unmapped") {
		t.Fatal(got)
	}
	if got := c.run("plan-validate", path, "--json"); !strings.Contains(got, `"status":"ready"`) || !strings.Contains(got, `"session_checks":["go test ./..."]`) {
		t.Fatal(got)
	}
	write(source)
	if got := c.run("plan-import", path); got != "1\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-preview"); !strings.Contains(got, "Unmapped criteria") || !strings.Contains(got, "Unknown owner") {
		t.Fatal(got)
	}
	if got := c.run("task-show", "2", "--json"); !strings.Contains(got, `"criteria":[{"id":1,"text":"Visible"}]`) || !strings.Contains(got, `"checks":"- focused"`) || !strings.Contains(got, `"session_checks":null`) {
		t.Fatal(got)
	}
	c.reject("unmapped criteria", "plan-approve", "--revision", "1")
	if requests.Load() != 0 {
		t.Fatal(requests.Load())
	}
}

func TestPlanValidateDistinctChecks(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	path := c.cmd("server-state").Dir + "/checks.md"
	const source = "# Goal\n## Checks\n- go  test\n- Build\n- go\ttest\n- Go test\n## Task 1 Resize\n### Checks\n- Build\n- go test\n- go  test\n- Go test\n## Task 2 Export\n### Checks\n- Build\n- Build"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	const want = `Ready for approval
Session checks:
  - go test
  - Build
  - Go test
Task 1 Resize
  Criteria: none
  Check: Build
  Check: go test
  Check: Go test
Task 2 Export
  Criteria: none
  Check: Build
`
	if got := c.run("plan-validate", path); got != want {
		t.Fatal(got)
	}
	if got := c.run("plan-validate", path, "--json"); !strings.Contains(got, `"session_checks":["go test","Build","Go test"]`) ||
		!strings.Contains(got, `"checks":["Build","go test","Go test"]`) || !strings.Contains(got, `"checks":["Build"]`) {
		t.Fatal(got)
	}
}

func TestPlanValidateSession(t *testing.T) {
	c := newEditor(t, "# Goal\n## Implementation\n- [x] First\n- [ ] Second\n  - Check: focused")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	path := c.cmd("server-state").Dir + "/input.md"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	export := c.run("plan-export")
	header, tasks, ok := strings.Cut(export, "## Task 1 First")
	first, second, found := strings.Cut(tasks, "## Task 2 Second")
	if !ok || !found || !strings.Contains(first, "Closed by import") {
		t.Fatal(export)
	}
	reordered := header + "## Task 2 Second" + second + "\n## Task 1 First" + first
	status := c.run("session-status", "--json")
	history := c.run("session-history", "--json")
	progress := c.run("task-list", "--json")
	c.reject("plan-export", "plan-validate", path)
	c.reject("explicit IDs", "plan-import", path)
	write(reordered)
	for _, mode := range [][]string{nil, {"--json"}} {
		args := append([]string{"plan-validate", path}, mode...)
		got := c.run(args...)
		if got != c.run(args...) || strings.Index(got, "Second") < 0 || strings.Index(got, "First") <= strings.Index(got, "Second") {
			t.Fatal(got)
		}
	}
	for _, item := range []struct{ body, diagnostic, importHint string }{
		{reordered + "\n## Task 2 Duplicate", "Task, Requirement or Criterion", "duplicate"},
		{reordered + "\n### Requires\n- 9", "Requires", "task not found"},
		{reordered + "\n### Requires\n- 2\n## Task 3 Third\n### Requires\n- 3", "Requires", "itself"},
		{strings.Replace(reordered, "## Task 2 Second", "## Task 2 Second\n### Requires\n- 1", 1) + "\n### Requires\n- 2", "Requires", "cycle"},
	} {
		write(item.body)
		c.reject(item.diagnostic, "plan-validate", path, "--json")
		c.reject(item.importHint, "plan-import", path)
	}
	c.reject("open plan file", "plan-validate", "absent")
	if c.run("session-status", "--json") != status || c.run("session-history", "--json") != history ||
		c.run("task-list", "--json") != progress || c.run("plan-export") != export {
		t.Fatal("validation changed workflow state")
	}
	var log rpc.History
	raw := c.run("session-history", "--commands", "--json")
	if err := json.Unmarshal([]byte(raw), &log); err != nil || log.Commands == nil || strings.Contains(raw, "Duplicate") {
		t.Fatal(raw, err)
	}
	var outcomes []string
	for _, row := range log.Commands.Rows {
		if row.Command == "plan-validate" {
			outcomes = append(outcomes, row.Origin+" "+row.Outcome)
		}
	}
	if strings.Join(outcomes, ",") != "server rejected,server succeeded,server succeeded,server succeeded,server succeeded,server rejected,server rejected,server rejected,server rejected,client rejected" {
		t.Fatal(outcomes)
	}
	write(reordered)
	if got := c.run("plan-import", path); got != "2\n" {
		t.Fatal(got)
	}
	preview := c.run("plan-preview")
	if !strings.Contains(preview, "Task 2 Second") || !strings.Contains(preview, "Task 1 First") || strings.Index(preview, "Second") > strings.Index(preview, "First") {
		t.Fatal(preview)
	}
	if got := c.run("plan-import", path); got != "3\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "3")
	write("# Goal\n## Task 1 First")
	c.run("plan-validate", path)
	c.run("task-start", "2")
	c.reject("open steps", "plan-import", path)
	c.reject("Task 2. Keep the active task", "plan-validate", path)
}

func TestPlanValidateTaskConflicts(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 10 Ten\n## Task 2 Two\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	dir := c.cmd("server-state").Dir
	keep := dir + "/keep.md"
	if err := os.WriteFile(keep, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(c.run("step-start", "first", "--task-id", "10"))
	second := strings.TrimSpace(c.run("step-start", "second", "--task-id", "2"))
	for range 2 {
		c.reject("Task 2. Keep the active task", "plan-validate", keep, "--json")
	}
	c.reject("cannot remove an active task. Finish its open steps first", "plan-import", keep)
	c.run("step-finish", second, "--outcome", "succeeded")
	c.reject("Task 10. Keep the active task", "plan-validate", keep)
	c.run("step-finish", first, "--outcome", "succeeded")
	c.run("plan-import", keep)
	c.run("plan-approve", "--revision", "2")
	for range 2 {
		c.reject("Task 2. Retired task ID. Assign a new ID", "plan-validate", dir+"/input.md")
	}
	c.reject("retired task ID. Use a new ID", "plan-import", dir+"/input.md")
}
