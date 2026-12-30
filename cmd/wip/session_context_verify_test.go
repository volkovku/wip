package main_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionContextVerify(t *testing.T) {
	c := newEditor(t, "# Reader\n## Checks\n- Build\n- Build\n- Firefox dashboard\n## Task 1 Final testing #1\n### Checks\n- Build\n- Firefox")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	cp := c.saveSnapshot(0, "A")
	c.run("task-start", "1", "--actor", "tdd")
	report := func(name, state, digest string) string {
		return strings.NewReplacer("go test ./ui", name, "passed", state, `"A"`, fmt.Sprintf("%q", digest)).Replace(earlyPass)
	}
	task := c.reviewEvent("task-check", "1", report("Build", "passed", "A"))
	c.reviewEvent("session-verify", report("Firefox", "passed", "A"))
	build := c.reviewEvent("session-verify", report("Build", "passed", "A"))
	c.run("check-edit", "Build", "--new-name", "Compile")
	got := c.view("verify")
	check := got.View.Verify
	if got.Task.Claim.Actor != "tdd" || got.Draft == nil || check == nil || check.TaskID != 1 || !reflect.DeepEqual(check.Session, []rpc.ContextCheck{{Name: "Build", Position: 1, EventID: build, Outcome: "passed"}, {Name: "Firefox dashboard", Position: 3, Outcome: "missing"}}) || !reflect.DeepEqual(check.Task, []rpc.ContextCheck{{Name: "Build", Position: 1, EventID: task, Outcome: "passed"}, {Name: "Firefox", Position: 2, Outcome: "missing"}}) || got.Checks.Pending != 1 || got.Checks.First.Position != 3 {
		t.Fatal(got, check)
	}
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if !reflect.DeepEqual(got, c.view("verify")) {
		t.Fatal("restart changed applicable reports")
	}
	c.run("plan-discard", "--revision", "2")
	failed := c.reviewEvent("session-verify", report("Firefox dashboard", "failed", "A"))
	got = c.view("verify")
	if got.View.Verify.Session[1].EventID != failed || got.Checks.First.Outcome != "failed" {
		t.Fatal(got)
	}
	invalid := c.reviewEvent("session-verify", report("Firefox dashboard", "invalidated", "A"))
	got = c.view("verify")
	if got.View.Verify.Session[1].EventID != invalid || got.Checks.First.Outcome != "invalidated" {
		t.Fatal(got)
	}
	cp = c.saveSnapshot(cp, "B")
	c.reviewEvent("session-verify", report("Firefox dashboard", "passed", "A"))
	c.saveSnapshot(cp, "A")
	got = c.view("verify")
	if got.Checks.Pending != 2 || got.View.Verify.Session[0].EventID != 0 || got.View.Verify.Session[1].EventID != 0 {
		t.Fatal(got)
	}
	c.reviewEvent("session-verify", report("Build", "passed", "A"))
	c.reviewEvent("session-verify", report("Firefox dashboard", "passed", "A"))
	got = c.view("verify")
	if got.Checks.Pending != 0 || got.Checks.First != nil || got.Source.Digest != "A" {
		t.Fatal(got)
	}
}

func TestSessionContextVerifyBounds(t *testing.T) {
	c := newEditor(t, "# Reader\n## Checks\n- "+strings.Repeat("<界", 4000)+"\n- Final\n## Task 1 Testing")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	got := c.view("verify")
	if got.Checks.Required != 2 || got.Checks.Pending != 2 || got.Checks.First.Position != 1 || got.View.Omitted["session"] != 2 || len(got.View.Verify.Session) != 0 || len(got.View.FollowUp) == 0 {
		t.Fatal(got)
	}
}
