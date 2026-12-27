package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestStoredPlanWorkflow(t *testing.T) {
	home, binary, scope := isolated(t)
	dir := t.TempDir()
	worktree := dir + "/missing"
	cmd := func(args ...string) *exec.Cmd {
		c := command(t, binary, dir, home+"/data", args...)
		c.Env = append(c.Env, "PATH="+dir+"/absent")
		return c
	}
	output(t, cmd("server-start"))
	defer output(t, cmd("server-stop"))
	testOwner(t, scope)
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "reader", "--issue", "Improve navigation", "--branch", "demo", "--working-tree", worktree)))
	c := editorCLI{t, cmd, id}

	c.run("plan-edit", "--goal", "Preserve selection", "--description", "Resize only")
	c.run("task-add", "--summary", "Prepare fixture")
	c.run("task-add", "--summary", "Resize dialog")
	c.run("dependency-add", "2", "--requires", "1")
	c.run("requirement-add", "Keep links distinct")
	c.run("requirement-add", "Use the second link", "--task-id", "2")
	c.run("criterion-add", "2", "Second link stays selected")
	c.run("example-add", "2", "│  First   Second │\n│  Enter to open  │")
	c.run("example-add", "2", "│ First  │\n│ Second │")
	c.run("check-add", "Focused", "--task-id", "2")
	c.run("check-add", "Suite")

	var validation rpc.PlanValidation
	raw := c.run("plan-validate", "--json")
	if err := json.Unmarshal([]byte(raw), &validation); err != nil || validation.Revision != 11 ||
		validation.Approval != "pending" || validation.Status != "ready" || !slices.Equal(validation.SessionChecks, []string{"Suite"}) ||
		len(validation.Tasks) != 2 || validation.Tasks[0].TaskID != 1 || validation.Tasks[1].TaskID != 2 ||
		!slices.Equal(validation.Tasks[1].Requires, []int64{1}) || !slices.Equal(validation.Tasks[1].Checks, []string{"Focused"}) ||
		!slices.Equal(validation.Tasks[1].Criteria, []rpc.Rule{{ID: 1, Text: "Second link stays selected"}}) {
		t.Fatal(raw, err)
	}
	revision := fmt.Sprint(validation.Revision)
	var preview rpc.PlanPreviewResult
	raw = c.run("plan-preview", "--revision", revision, "--json")
	if err := json.Unmarshal([]byte(raw), &preview); err != nil || preview.Revision != validation.Revision || preview.Approval != "pending" {
		t.Fatal(raw, err)
	}
	for _, text := range []string{"Preserve selection", "Resize only", "Keep links distinct", "Use the second link", "Enter to open", "│ Second │"} {
		if !strings.Contains(preview.HTML, text) {
			t.Fatal("missing preview content", text)
		}
	}
	c.run("plan-approve", "--revision", revision)
	c.reject("blocked", "task-start", "2")
	c.run("task-start", "1")
	c.run("task-done", "1")
	c.run("task-start", "2")

	report := func(name string, criterion string) string {
		return fmt.Sprintf(`{"reporter":"Ada","revision":%s,"name":%q,"outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"A"%s}`, revision, name, criterion)
	}
	c.reject("criterion_id 1", "task-done", "2")
	c.run("task-check", "2", report("Selection", `,"criterion_id":1`))
	c.reject("Focused", "task-done", "2")
	c.run("task-check", "2", report("Focused", ""))
	c.run("task-done", "2")
	review := fmt.Sprintf(`{"reporter":"Lin","revision":%s,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}`, revision)
	c.reject("checks", "session-review", review)
	c.reject("checks", "session-finish")
	c.run("session-verify", report("Suite", ""))
	c.run("session-review", review)
	c.run("session-finish")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"finished"`) {
		t.Fatal(got)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
