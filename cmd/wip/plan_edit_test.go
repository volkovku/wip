package main_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

type editorCLI struct {
	t   *testing.T
	cmd func(...string) *exec.Cmd
	id  string
}

func newEditor(t *testing.T, markdown string) editorCLI {
	t.Helper()
	cmd, _ := sessionServer(t)
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "editor", "--issue", "Issue goal\nExtra details", "--branch", "demo", "--working-tree", "/missing")))
	cli := editorCLI{t, cmd, id}
	if markdown != "" {
		path := cmd("server-state").Dir + "/input.md"
		if err := os.WriteFile(path, []byte(markdown), 0600); err != nil {
			t.Fatal(err)
		}
		cli.run("plan-import", path)
	}
	return cli
}

func (c editorCLI) run(args ...string) string {
	c.t.Helper()
	return output(c.t, c.cmd(append(args, "--session-id", c.id)...))
}

func (c editorCLI) reject(hint string, args ...string) {
	c.t.Helper()
	failure(c.t, c.cmd(append(args, "--session-id", c.id)...), hint)
}

func TestEditorAdd(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input, goal  string
		id, revision int64
	}{
		{"", "Issue goal", 1, 1},
		{"# Goal\n## Task 7 Keep\n", "Goal", 8, 2},
	} {
		t.Run(tc.goal, func(t *testing.T) {
			c := newEditor(t, tc.input)
			defer output(t, c.cmd("server-stop"))
			if tc.input != "" {
				c.run("plan-approve", "--revision", "1")
			}
			before := c.run("session-history", "--json")
			if _, err := c.cmd("task-add", "--session-id", c.id, "--summary", " ").Output(); err == nil {
				t.Fatal("blank summary accepted")
			}
			if got := c.run("session-history", "--json"); got != before {
				t.Fatal(got)
			}
			raw := c.run("task-add", "--summary", "Check <links>", "--details", "Read https://example.invalid", "--json")
			var result rpc.EditResult
			if err := json.Unmarshal([]byte(raw), &result); err != nil || result.SessionID != c.id || result.ProjectID != "editor" || result.TaskID != tc.id || result.Revision != tc.revision || result.Approval != "pending" {
				t.Fatal(raw, err)
			}
			for _, view := range []string{"plan-preview", "plan-export"} {
				doc := c.run(view)
				if !strings.Contains(doc, tc.goal) || !strings.Contains(doc, "Read https://example.invalid") || strings.Contains(doc, "Extra details") {
					t.Fatal(doc)
				}
			}
			if tc.input != "" && !strings.HasSuffix(c.run("plan-export", "--revision", "1"), "approval approved -->\n\n# Goal\n\n## Task 7 Keep\n") {
				t.Fatal("original plan changed")
			}
			history := c.run("session-history", "--json")
			var events rpc.History
			if err := json.Unmarshal([]byte(history), &events); err != nil {
				t.Fatal(err)
			}
			event := events.Events[len(events.Events)-1]
			if event.Kind != "task-added" || event.TaskID == nil || *event.TaskID != tc.id || event.Revision == nil || *event.Revision != tc.revision {
				t.Fatal(history)
			}
			log := c.run("session-history", "--commands", "--json")
			var tracked rpc.History
			if err := json.Unmarshal([]byte(log), &tracked); err != nil || tracked.Commands == nil {
				t.Fatal(err, log)
			}
			var added []rpc.CommandCall
			for _, row := range tracked.Commands.Rows {
				if row.Command == "task-add" {
					added = append(added, row)
				}
			}
			if len(added) != 2 || added[0].Origin != "client" || added[0].Outcome != "rejected" || added[1].Outcome != "succeeded" || added[1].ID != event.InvocationID || added[1].TaskID == nil || *added[1].TaskID != tc.id || strings.Contains(log, "Check <links>") {
				t.Fatalf("task-add attempts: %+v", added)
			}
		})
	}
}
func TestEditorOrder(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 3 Middle\nOriginal details\n### Examples\nKeep this\n## Task 9 Last")
	defer output(t, c.cmd("server-stop"))
	c.run("task-edit", "3", "--summary", "New")
	if show := c.run("task-show", "3", "--json"); !strings.Contains(show, `"details":"Original details"`) {
		t.Fatal(show)
	}
	c.run("task-edit", "3", "--details", "Changed")
	if show := c.run("task-show", "3", "--json"); !strings.Contains(show, `"summary":"New"`) || !strings.Contains(show, `"details":"Changed"`) || !strings.Contains(show, "Keep this") {
		t.Fatal(show)
	}
	for _, step := range []struct {
		position, revision, first string
		order                     []string
	}{
		{"1", "4", "3", []string{"3 New", "1 First", "9 Last"}},
		{"2", "5", "1", []string{"1 First", "3 New", "9 Last"}},
		{"3", "6", "1", []string{"1 First", "9 Last", "3 New"}},
	} {
		c.run("task-move", "3", "--position", step.position)
		c.run("plan-approve", "--revision", step.revision)
		if got := c.run("session-next", "--json"); !strings.Contains(got, `"task_id":`+step.first) {
			t.Fatal(got)
		}
		for _, view := range []string{"task-list", "plan-export", "plan-preview"} {
			doc := c.run(view)
			for _, line := range step.order {
				if view == "task-list" {
					line = strings.Replace(line, " ", " open ", 1)
				}
				_, tail, ok := strings.Cut(doc, line)
				if !ok {
					t.Fatal(view, line, doc)
				}
				doc = tail
			}
		}
	}
	before := c.run("session-history", "--json")
	c.reject("position", "task-move", "3", "--position", "4")
	c.reject("invalid plan", "task-edit", "3", "--details", "## Task 4 Inject")
	c.reject("task not found", "task-edit", "2", "--summary", "Missing")
	for _, bad := range [][]string{{"task-edit", "3"}, {"task-edit", "3", "--summary", "a\nb"}, {"task-move", "3", "--position", "0"}, {"task-edit", "3", "--summary", "--details", "bad"}} {
		if _, err := c.cmd(append(bad, "--session-id", c.id)...).Output(); err == nil {
			t.Fatal(bad)
		}
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("task-edit", "3", "--details=")
	if show := c.run("task-show", "3", "--json"); !strings.Contains(show, `"details":"Changed"`) {
		t.Fatal(show)
	}
	c.run("plan-approve", "--revision", "7")
	if show := c.run("task-show", "3", "--json"); !strings.Contains(show, `"details":""`) {
		t.Fatal(show)
	}
}
func TestEditorDelete(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 5 Original")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "5")
	before := c.run("session-history", "--json")
	c.reject("active", "task-delete", "5")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("task-done", "5")
	c.run("task-delete", "5")
	c.reject("task not found", "task-delete", "5")
	if got := c.run("task-show", "5", "--json"); !strings.Contains(got, `"status":"closed"`) {
		t.Fatal(got)
	}
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"draft":{"revision":2,"approval":"pending"}`) {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "2")
	c.reject("task not found", "task-show", "5")
	if got := c.run("task-list", "--json"); !strings.Contains(got, `"tasks":[]`) {
		t.Fatal(got)
	}
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"review"`) {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "1"); !strings.Contains(got, "## Task 5 Original") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "5", "--json"); !strings.Contains(got, "task-deleted") || !strings.Contains(got, "task-completed") {
		t.Fatal(got)
	}
	path := c.cmd("server-state").Dir + "/empty.md"
	if err := os.WriteFile(path, []byte(c.run("plan-export")), 0600); err != nil {
		t.Fatal(err)
	}
	c.run("plan-import", path)
	if got := c.run("task-add", "--summary", "Later"); got != "6\n" {
		t.Fatal(got)
	}
	c.reject("retired", "plan-import", c.cmd("server-state").Dir+"/input.md")
}
func TestEditorDependencies(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 3 Follower\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("dependency-add", "3", "--requires", "2")
	c.run("dependency-add", "3", "--requires", "1")
	before := c.run("session-history", "--json")
	c.reject("task not found", "dependency-add", "3", "--requires", "9")
	c.reject("task not found", "dependency-add", "9", "--requires", "3")
	c.reject("itself", "dependency-add", "3", "--requires", "3")
	c.reject("already", "dependency-add", "3", "--requires", "2")
	c.reject("cycle", "dependency-add", "2", "--requires", "3")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "3")
	if got := c.run("dependency-list", "3", "--json"); !strings.Contains(got, `"prerequisites":[{"task_id":1,"status":"open"},{"task_id":2,"status":"open"}]`) {
		t.Fatal(got)
	}
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"unmet_prerequisites":[1,2]`) {
		t.Fatal(got)
	}
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"task_id":1`) {
		t.Fatal(got)
	}
	c.reject("blocked", "task-start", "3")
	c.run("task-done", "1")
	if got := c.run("dependency-list", "3", "--json"); !strings.Contains(got, `"task_id":1,"status":"closed"`) {
		t.Fatal(got)
	}
	c.reject("blocked", "task-start", "3")
	c.run("task-done", "2")
	c.run("task-start", "3")
}
func TestEditorDependencyRemoval(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 3 Follower\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("dependency-add", "3", "--requires", "2")
	c.run("dependency-add", "3", "--requires", "1")
	c.run("task-move", "3", "--position", "2")
	c.run("plan-approve", "--revision", "4")
	c.run("task-done", "1")
	c.run("task-block", "3", "--reason", "Wait for review")
	before := c.run("session-history", "--json")
	c.reject("dependencies", "task-delete", "1")
	c.reject("dependencies", "task-delete", "3")
	c.reject("dependency not found", "dependency-remove", "2", "--requires", "1")
	if got := c.run("dependency-list", "3", "--json"); !strings.Contains(got, `"approval":"approved"`) || !strings.Contains(got, `"task_id":1,"status":"closed"`) {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("dependency-remove", "3", "--requires", "2")
	if got := c.run("dependency-list", "3", "--json"); !strings.Contains(got, `"approval":"pending"`) || !strings.Contains(got, `"prerequisites":[{"task_id":1,"status":"closed"}]`) {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "5")
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"block_reason":"Wait for review"`) || !strings.Contains(got, `"unmet_prerequisites":[]`) {
		t.Fatal(got)
	}
	c.reject("blocked", "task-start", "3")
	c.run("task-unblock", "3")
	c.run("task-start", "3")
}
func (c editorCLI) views(included, excluded []string) {
	c.t.Helper()
	for _, view := range []string{"plan-preview", "plan-export"} {
		doc := c.run(view)
		for _, text := range included {
			if !strings.Contains(doc, text) {
				c.t.Fatal(doc, text)
			}
		}
		for _, text := range excluded {
			if strings.Contains(doc, text) {
				c.t.Fatal(doc, text)
			}
		}
	}
}

func TestEditorRequirements(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-check", "1", failedCheck)
	for _, item := range []struct {
		id, text string
		scope    []string
	}{
		{"1", "Shared", nil}, {"2", "Local A", []string{"--task-id", "1"}}, {"3", "Local B", []string{"--task-id", "2"}},
	} {
		if got := c.run(append([]string{"requirement-add", item.text}, item.scope...)...); got != item.id+"\n" {
			t.Fatal(got)
		}
		c.views([]string{"Requirement " + item.id, item.text}, nil)
	}
	c.run("plan-approve", "--revision", "4")
	before := c.run("session-history", "--json")
	for _, item := range []struct{ id, include, exclude string }{{"1", "Local A", "Local B"}, {"2", "Local B", "Local A"}} {
		for _, args := range [][]string{{"task-show", item.id}, {"requirement-list", "--task-id", item.id}} {
			raw := c.run(append(args, "--json")...)
			if !strings.Contains(raw, "Shared") || !strings.Contains(raw, item.include) || strings.Contains(raw, item.exclude) || !strings.Contains(raw, `"approval":"approved"`) {
				t.Fatal(raw)
			}
		}
	}
	if got := c.run("requirement-list", "--json"); !strings.Contains(got, "Local A") || !strings.Contains(got, "Local B") {
		t.Fatal(got)
	}
	c.reject("task not found", "requirement-add", "Unknown", "--task-id", "8")
	c.reject("task not found", "requirement-list", "--task-id", "8")
	c.reject("requirement not found", "requirement-edit", "4", "Unknown")
	c.reject("requirement not found", "requirement-delete", "4")
	if got := c.run("session-history", "--json"); got != before || !strings.Contains(got, "One assertion failed") {
		t.Fatal(got)
	}
	c.run("requirement-edit", "2", "Updated")
	c.views([]string{"Requirement 2", "Updated", "Local B", "Shared", "pending"}, []string{"Local A"})
	c.run("requirement-delete", "3")
	c.views([]string{"Requirement 2", "Updated", "Shared"}, []string{"Local B", "Requirement 3"})
	if got := c.run("requirement-add", "New"); got != "4\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "4"); !strings.Contains(got, "Local A") || !strings.Contains(got, "Local B") {
		t.Fatal(got)
	}
}
func TestEditorCriteria(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Requirement 1\nShared\n## Task 1 First\n### Criterion 7\nImported\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	if got := c.run("criterion-add", "1", "Check A"); got != "8\n" {
		t.Fatal(got)
	}
	c.views([]string{"Criterion 8", "Check A", "Imported"}, nil)
	if got := c.run("criterion-add", "2", "Check B"); got != "9\n" {
		t.Fatal(got)
	}
	c.views([]string{"Criterion 9", "Check B", "Check A"}, nil)
	c.run("plan-approve", "--revision", "3")
	report := strings.NewReplacer(`"revision":1`, `"revision":3,"criterion_id":8`, "failed", "passed").Replace(failedCheck)
	c.run("task-check", "1", report)
	before := c.run("session-history", "--json")
	for _, view := range []string{"criterion-list", "task-show"} {
		if got := c.run(view, "1", "--json"); !strings.Contains(got, "Check A") || strings.Contains(got, "Check B") || !strings.Contains(got, `"approval":"approved"`) {
			t.Fatal(got)
		}
		if got := c.run(view, "2", "--json"); !strings.Contains(got, "Check B") || strings.Contains(got, "Check A") || strings.Contains(got, "Imported") {
			t.Fatal(got)
		}
	}
	c.reject("task not found", "criterion-add", "4", "Missing")
	c.reject("task not found", "criterion-list", "4")
	c.reject("criterion not found", "criterion-edit", "88", "Absent")
	c.reject("criterion not found", "criterion-delete", "88")
	if got := c.run("session-history", "--json"); got != before || !strings.Contains(got, `"criterion_id":8`) {
		t.Fatal(got)
	}
	c.run("criterion-edit", "8", "Revised")
	c.views([]string{"Criterion 8", "Revised", "pending"}, []string{"Check A"})
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"criterion_id":8`) || !strings.Contains(got, "Check A") || strings.Contains(got, "Revised") {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "4")
	if got := c.run("task-show", "1", "--json"); strings.Contains(got, `"criterion_id":8`) || !strings.Contains(got, "Revised") {
		t.Fatal(got)
	}
	c.run("criterion-delete", "9")
	c.views([]string{"Criterion 8", "Revised"}, []string{"Criterion 9", "Check B"})
	if got := c.run("criterion-add", "2", "New"); got != "10\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "3"); !strings.Contains(got, "Check A") || !strings.Contains(got, "Check B") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); !strings.Contains(got, `"criterion_id":8`) {
		t.Fatal(got)
	}
}

func TestEditorUnsafeIssueGoal(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	defer output(t, cmd("server-stop"))
	path := cmd("server-state").Dir + "/issue"
	const issue = "Goal\x1b[31mred\nBody"
	if err := os.WriteFile(path, []byte(issue), 0600); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "editor", "--issue", path, "--branch", "demo", "--working-tree", "/missing")))
	c := editorCLI{t, cmd, id}
	before := c.run("session-history", "--json")
	c.reject("invalid plan", "task-add", "--summary", "First")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.reject("no plan", "plan-export")
	if err := os.WriteFile(path, []byte("# Safe\n## Task 1 First"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := c.run("plan-import", path); got != "1\n" {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "Second"); got != "2\n" {
		t.Fatal(got)
	}
	var status rpc.SessionStatus
	if raw := c.run("session-status", "--json"); json.Unmarshal([]byte(raw), &status) != nil || status.Issue.Value != issue {
		t.Fatal(raw)
	}
}

func TestEditorMissingFlagValue(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	before := c.run("session-history", "--json")
	for _, flag := range []string{"--summary", "--details"} {
		cmd := c.cmd("task-edit", "1", flag, "--session-id", c.id)
		if _, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 2 {
			t.Fatal(flag, err)
		}
	}
	cmd := c.cmd("task-edit", "1", "--summary", "--session-id", c.id, "--session-id", c.id)
	if _, err := cmd.Output(); err == nil {
		t.Fatal("duplicate selector accepted")
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	var log rpc.History
	if got := c.run("session-history", "1", "--commands", "--json"); json.Unmarshal([]byte(got), &log) != nil || len(log.Commands.Rows) != 2 {
		t.Fatal(got)
	}
	for _, row := range log.Commands.Rows {
		if row.Command != "task-edit" || row.Origin != "client" || row.Outcome != "rejected" || row.TaskID == nil || *row.TaskID != 1 {
			t.Fatal(row)
		}
	}
	c.run("task-edit", "1", "--summary=--literal")
	if got := c.run("plan-export"); !strings.Contains(got, "## Task 1 --literal") {
		t.Fatal(got)
	}
}

func TestTaskAddRequiresChain(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	other := editorCLI{t, c.cmd, strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "editor", "--issue", "Issue goal", "--branch", "demo", "--working-tree", "/missing")))}
	first := strings.TrimSpace(c.run("task-add", "--summary", "Prepare"))
	raw := c.run("task-add", "--summary", "Check", "--requires", first, "--json")
	var second rpc.EditResult
	if err := json.Unmarshal([]byte(raw), &second); err != nil || second.TaskID != 2 || second.Requires != 1 || second.Revision != 2 || second.Approval != "pending" {
		t.Fatal(raw, err)
	}
	secondID := strconv.FormatInt(second.TaskID, 10)
	third := strings.TrimSpace(c.run("task-add", "--summary", "Review", "--details", "Compare results", "--requires", secondID))
	if first != "1" || third != "3" {
		t.Fatal(first, third)
	}
	if got := c.run("session-history", "--json"); strings.Count(got, "task-added") != 3 || strings.Contains(got, "dependency-added") {
		t.Fatal(got)
	}
	other.run("task-add", "--summary", "Prepare")
	other.run("task-add", "--summary", "Check")
	other.run("dependency-add", "2", "--requires", "1")
	other.run("task-add", "--summary", "Review", "--details", "Compare results")
	other.run("dependency-add", "3", "--requires", "2")
	for _, args := range [][]string{{"plan-validate"}, {"plan-preview"}, {"plan-export"}, {"dependency-list", "2"}, {"dependency-list", "3"}} {
		got := c.run(args...)
		want := other.run(args...)
		if strings.Replace(got, "Revision 3", "Revision 5", 1) != want && strings.Replace(got, "revision 3", "revision 5", 1) != want {
			t.Fatal(args, got, want)
		}
	}
	c.run("plan-approve", "--revision", "3")
	c.run("task-block", first, "--reason", "Wait for input")
	c.expectNext("blocked")
	for _, id := range []string{secondID, third} {
		c.reject("blocked", "task-start", id)
		c.reject("blocked", "task-done", id)
	}
	c.run("task-move", third, "--position", "1")
	c.run("plan-approve", "--revision", "4")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.expectNext("blocked")
	c.run("task-unblock", first)
	for i, id := range []string{first, secondID, third} {
		c.expectNext("start", `"task_id":`+id)
		if i < 2 {
			c.reject("blocked", "task-start", third)
			c.reject("blocked", "task-done", third)
		}
		c.run("task-start", id)
		c.run("task-done", id)
	}
	c.expectNext("review")
}

func TestTaskAddRequiresRollback(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	before := c.run("session-history", "--json")
	for _, id := range []string{"1", "99"} {
		c.reject("task", "task-add", "--summary", "Invalid", "--requires", id)
	}
	c.reject("No plan", "plan-validate")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("task-add", "--summary", "Keep")
	c.run("task-add", "--summary", "Remove")
	c.run("task-delete", "2")
	c.run("plan-approve", "--revision", "3")
	before = c.run("session-history", "--json")
	for _, id := range []string{"2", "3", "99"} {
		c.reject("task", "task-add", "--summary", "Invalid", "--requires", id)
	}
	for _, id := range []string{"", "0", "-1", "x", "9223372036854775808"} {
		cmd := c.cmd("task-add", "--session-id", c.id, "--summary", "Invalid", "--requires="+id)
		if out, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 2 || len(out) != 0 {
			t.Fatal(id, err)
		}
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "Draft"); got != "3\n" {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "Dependent", "--requires", "3", "--json"); !strings.Contains(got, `"requires":3`) || !strings.Contains(got, `"active_revision":3,"revision":5,"approval":"pending","task_id":4`) {
		t.Fatal(got)
	}
	if got := c.run("task-list"); got != "#1 open Keep\n" {
		t.Fatal(got)
	}
	c.run("plan-discard", "--revision", "5")
	c.expectNext("start", `"task_id":1`)
	c.reject("task not found", "task-add", "--summary", "Discarded", "--requires", "3")
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"revision":3,"approval":"approved"`) || strings.Contains(got, "requires") {
		t.Fatal(got)
	}
}
