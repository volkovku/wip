package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestDelivery(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	const destination = "/missing/checkout"
	review := bindSnapshot(approvalReport, "A")
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	plan := c.run("plan-preview")
	apply := []string{"step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"}
	test := []string{"step-start", "Destination testing", "--delivery-task", "3", "--actor", "tdd"}
	c.reject("delivery", apply...)
	c.reject("delivery", "session-review", approvalReport, "--delivery", destination)
	c.reviewEvent("session-review", review, "--delivery", destination)
	c.expectNext("step-start", "Apply changes", "2")
	c.reject("Apply changes", "session-finish")
	c.reject("Apply changes", test...)
	c.reject("Apply changes", "session-review", review)
	c.reject("Apply changes", "session-review", review, "--delivery", destination)
	c.reject("task not found", "step-start", "Apply changes", "--task-id", "2")
	ordinary := strings.TrimSpace(c.run("step-start", "Apply changes"))
	c.run("step-finish", ordinary, "--outcome", "succeeded")
	c.expectNext("step-start", "Apply changes")
	first := strings.TrimSpace(c.run(apply...))
	c.expectNext("step-finish", first, "lead")
	c.reject("step-finish", apply...)
	c.reject("step-finish", "session-review", review)
	c.reject("step-finish", "session-finish")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.expectNext("step-finish", first, "lead")
	c.run("step-finish", first, "--outcome", "failed")
	c.reject("already finished", "step-finish", first, "--outcome", "succeeded")
	c.reject("Apply changes", test...)
	retry := strings.TrimSpace(c.run(apply...))
	if first == retry {
		t.Fatal("retry reused a step")
	}
	c.run("step-finish", retry, "--outcome", "succeeded")
	c.expectNext("step-start", "Destination testing")
	c.reject("Destination testing", "session-finish")
	c.reject("Destination testing", apply...)
	check := strings.TrimSpace(c.run(test...))
	c.run("step-finish", check, "--outcome", "failed")
	c.reject("Destination testing", "session-finish")
	check = strings.TrimSpace(c.run(test...))
	c.run("step-finish", check, "--outcome", "succeeded")
	c.expectNext("session-finish")
	c.reject("delivery", test...)
	if history := c.run("session-history", "--json"); strings.Count(history, `"outcome":"failed"`) != 2 || !strings.Contains(history, destination) {
		t.Fatal(history)
	}
	if plan != c.run("plan-preview") {
		t.Fatal("delivery changed the approved plan")
	}
	c.run("session-finish")
}

func TestDeliveryCommandHistory(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")

	for _, flags := range [][]string{
		{"--delivery-task", "2"},
		{"--delivery-task=2", "--task-id", "1"},
		{"--delivery-task", "2", "--delivery-task", "3"},
		{"--delivery-task=invalid"},
	} {
		cmd := c.cmd(append([]string{"step-start", "Apply changes", "--session-id", c.id}, flags...)...)
		if out, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 2 || len(out) != 0 {
			t.Fatal(flags, err, string(out))
		}
	}
	log := func(filter ...string) []rpc.CommandCall {
		t.Helper()
		raw := c.run(append([]string{"session-history", "--commands", "--json"}, filter...)...)
		var history rpc.History
		if err := json.Unmarshal([]byte(raw), &history); err != nil || history.Commands == nil {
			t.Fatal(raw, err)
		}
		var rows []rpc.CommandCall
		for _, row := range history.Commands.Rows {
			if row.Command == "step-start" && row.Origin == "client" && row.Outcome == "rejected" {
				rows = append(rows, row)
			}
		}
		return rows
	}
	if rows := log("2"); len(rows) != 1 || rows[0].TaskID == nil || *rows[0].TaskID != 2 {
		t.Fatalf("delivery task history: %+v", rows)
	}
	rows := log()
	if len(rows) != 4 {
		t.Fatal(rows)
	}
	for _, row := range rows[1:] {
		if row.TaskID != nil {
			t.Fatal("ambiguous selector attributed to a task", row)
		}
	}
}

func TestDeliveryStaleReview(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	attempt := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"))
	c.run("task-reopen", "1", "--reason", "Repeat the work")
	c.reject("stale", "step-finish", attempt, "--outcome", "succeeded")
	c.run("step-finish", attempt, "--outcome", "interrupted")
	c.run("task-done", "1")
	c.reject("delivery", "session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	c.reject("stale", "step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead")
	c.expectNext("step-start", "Apply changes", "4")
}
