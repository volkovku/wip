package main_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) namedStart(name string, args ...string) int64 {
	c.t.Helper()
	var start rpc.StepStartResult
	raw := c.run(append([]string{"step-start", name, "--json"}, args...)...)
	if err := json.Unmarshal([]byte(raw), &start); err != nil || start.SessionID != c.id || start.StepID <= 0 {
		c.t.Fatal(raw, err)
	}
	return start.StepID
}

func (c editorCLI) namedHistory(args ...string) rpc.History {
	c.t.Helper()
	var history rpc.History
	raw := c.run(append([]string{"session-history", "--json"}, args...)...)
	if err := json.Unmarshal([]byte(raw), &history); err != nil || history.SessionID != c.id {
		c.t.Fatal(raw, err)
	}
	return history
}

func TestSessionContextVerifyNamed(t *testing.T) {
	c := newEditor(t, "# Reader\n## Checks\n- Final testing #2\n## Task 1 Resize\n## Task 2 Verify")
	defer output(t, c.cmd("server-stop"))
	if got := c.view("verify"); got.View.Verify != nil {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "1")
	c.saveSnapshot(0, "A")
	other := editorCLI{t, c.cmd, strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "other", "--issue", "Other", "--branch", "demo", "--working-tree", "/missing")))}
	other.namedStart("Final testing #2")
	baseline := c.view("verify")
	if text := c.run("session-context", "--view", "verify"); !strings.Contains(text, "No open named steps") {
		t.Fatal(text)
	}
	if !reflect.DeepEqual(baseline.View.Verify.NamedSteps, &rpc.ContextNamedSteps{Open: []rpc.ContextNamedStep{}, Recent: []rpc.ContextNamedStep{}}) {
		t.Fatalf("expected complete empty lists, got %+v", baseline.View.Verify)
	}
	const name = "Final testing #2"
	id := c.namedStart(name)
	before := c.run("session-history", "--json")
	status := c.run("session-status", "--json")
	calls := len(c.namedHistory("--commands").Commands.Rows)
	got := c.view("verify")
	text := c.run("session-context", "--view", "verify")
	if !reflect.DeepEqual(got, c.view("verify")) || before != c.run("session-history", "--json") || status != c.run("session-status", "--json") {
		t.Fatal("read changed workflow or projection")
	}
	// The first retrospective read appears in the second journal.
	rows := c.namedHistory("--commands").Commands.Rows[calls+1:]
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	for _, row := range rows[:3] {
		if row.Command != "session-context" || row.Outcome != "succeeded" {
			t.Fatal(row)
		}
	}
	open := rpc.ContextNamedStep{StepID: id, Name: name, State: "open"}
	if !reflect.DeepEqual(got.View.Verify.NamedSteps.Open, []rpc.ContextNamedStep{open}) || !strings.Contains(text, fmt.Sprintf("Open step #%d · %s", id, name)) {
		t.Fatal(got.View.Verify, text)
	}
	c.reviewEvent("session-verify", strings.Replace(earlyPass, "go test ./ui", name, 1))
	passed := c.view("verify")
	if passed.Checks.Pending != 0 || !reflect.DeepEqual(passed.View.Verify.NamedSteps, got.View.Verify.NamedSteps) {
		t.Fatal(passed)
	}
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if !reflect.DeepEqual(passed, c.view("verify")) {
		t.Fatal("restart changed open step")
	}
	c.run("step-finish", fmt.Sprint(passed.View.Verify.NamedSteps.Open[0].StepID), "--outcome", "succeeded")
	finished := rpc.ContextNamedStep{StepID: id, Name: name, State: "finished", Outcome: "succeeded"}
	want := &rpc.ContextNamedSteps{Open: []rpc.ContextNamedStep{}, Recent: []rpc.ContextNamedStep{finished}}
	if got := c.view("verify"); !reflect.DeepEqual(got.View.Verify.NamedSteps, want) {
		t.Fatal(got.View.Verify.NamedSteps)
	}
	claim := strings.TrimSpace(c.run("task-start", "1", "--actor", "tdd"))
	scoped := c.namedStart("implementation", "--task-id", "1")
	unsafe := c.namedStart("Check\n\x1b[2J")
	task := int64(1)
	want.Open = []rpc.ContextNamedStep{{StepID: unsafe, Name: "Check\n\x1b[2J", State: "open"}, {StepID: scoped, Name: "implementation", TaskID: &task, State: "open"}}
	got = c.view("verify")
	if fmt.Sprint(got.Task.Claim.StepID) != claim || !reflect.DeepEqual(got.View.Verify.NamedSteps, want) || !reflect.DeepEqual(c.view("verify", "--task-id", "2").View.Verify.NamedSteps, want) {
		t.Fatal(got)
	}
	text = c.run("session-context", "--view", "verify")
	if !strings.Contains(text, "Check\\n\\x1b[2J") || strings.Contains(text, "\x1b") || !strings.Contains(text, fmt.Sprintf("Finished step #%d · %s · succeeded", id, name)) {
		t.Fatal(text)
	}
	c.run("step-finish", fmt.Sprint(scoped), "--outcome", "failed")
	if got := c.view("verify"); fmt.Sprint(got.Task.Claim.StepID) != claim || len(got.View.Verify.NamedSteps.Open) != 1 || got.View.Verify.NamedSteps.Recent[0].StepID != scoped {
		t.Fatal(got)
	}
}

func TestSessionContextVerifyNamedReserved(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-add", "--review-task", "--summary", "Full review #2")
	review := c.namedStart("Full review #2", "--review-task", "2", "--actor", "review")
	if got := c.view("review"); got.View.Review.Round.Attempt.StepID != review {
		t.Fatal(got)
	}
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	apply := c.namedStart("Apply changes", "--delivery-task", "3", "--actor", "lead")
	if got := c.view("delivery"); got.View.Delivery.Apply.Attempt.StepID != apply {
		t.Fatal(got)
	}
	if got := c.view("verify").View.Verify.NamedSteps; got == nil || len(got.Open)+len(got.Recent) != 0 {
		t.Fatal(got)
	}
}
