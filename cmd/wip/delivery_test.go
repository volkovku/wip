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
	for _, tc := range []struct {
		name, trigger        string
		checkpoint, finished bool
	}{
		{"invalidation", "C", false, false},
		{"invalidation after transfer", "C", false, true},
		{"late invalidation", "C", true, false},
		{"same pair", "A", false, true},
		{"missing pair", "", false, true},
		{"digest only", "partial", false, true},
		{"base only", "base", false, true},
		{"revision", "approve", false, false},
		{"discarded draft", "discard", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			if tc.checkpoint {
				c.saveSnapshot(0, "A")
			}
			c.run("session-verify", earlyPass)
			if tc.checkpoint {
				c.run("session-verify", strings.Replace(earlyPass, `"A"`, `"C"`, 1))
			}
			first := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
			step := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"))
			if tc.finished {
				c.run("step-finish", step, "--outcome", "succeeded")
			}
			var cause int64
			trace := func(want int64) {
				t.Helper()
				var stats rpc.SessionStats
				if raw := c.run("session-stats", "--json"); json.Unmarshal([]byte(raw), &stats) != nil {
					t.Fatal(raw)
				}
				var count int
				for _, d := range stats.Details {
					if d.EventID == first || d.Kind == "step-started" && d.ReviewID == first {
						count++
						if d.SupersededBy != want || d.Kind == "step-started" && (d.ElapsedUS == nil || *d.ElapsedUS <= 0) {
							t.Errorf("event %d %s superseded by %d, want %d", d.EventID, d.Kind, d.SupersededBy, want)
						}
					}
				}
				if count != 2 {
					t.Fatal(stats.Details)
				}
			}
			switch tc.trigger {
			case "approve", "discard":
				c.run("plan-draft")
				c.run("plan-reject", "--revision", "2", "--reason", "Review the plan")
				trace(0)
				if tc.trigger == "discard" {
					c.run("plan-discard", "--revision", "2")
					trace(0)
					return
				}
				c.run("plan-approve", "--revision", "2")
				var history rpc.History
				if raw := c.run("session-history", "--json"); json.Unmarshal([]byte(raw), &history) != nil {
					t.Fatal(raw)
				}
				for _, event := range history.Events {
					if event.Kind == "plan-approved" && event.Revision != nil && *event.Revision == 2 {
						cause = event.ID
					}
				}
				if cause == 0 {
					t.Fatal("missing second approval")
				}
			default:
				report := strings.Replace(earlyPass, "passed", "invalidated", 1)
				switch tc.trigger {
				case "C":
					report = strings.Replace(report, `"A"`, `"C"`, 1)
				case "":
					report = strings.Replace(report, `,"source_revision":"base","source_digest":"A"`, "", 1)
				case "partial":
					report = strings.Replace(report, `,"source_revision":"base"`, "", 1)
				case "base":
					report = strings.Replace(report, `,"source_digest":"A"`, "", 1)
				}
				event := c.reviewEvent("session-verify", report)
				if tc.trigger == "C" && !tc.checkpoint {
					cause = event
				}
			}
			trace(cause)
			if cause == 0 {
				return
			}
			if !tc.finished {
				c.run("step-finish", step, "--outcome", "interrupted")
			}
			review := bindSnapshot(approvalReport, "A")
			if tc.trigger == "approve" {
				review = strings.Replace(review, `"revision":1`, `"revision":2`, 1)
			} else {
				c.run("session-verify", earlyPass)
			}
			c.reviewEvent("session-review", review, "--delivery", "/missing")
			trace(cause)
		})
	}
	for _, stage := range []string{"transfer", "destination", "source", "rollover"} {
		t.Run(stage, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			first := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
			attempt := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"))
			if stage != "transfer" {
				c.run("step-finish", attempt, "--outcome", "succeeded")
				attempt = strings.TrimSpace(c.run("step-start", "Destination testing", "--delivery-task", "3", "--actor", "tdd"))
			}
			var cause, checkpoint int64
			if stage == "source" || stage == "rollover" {
				if stage == "rollover" {
					checkpoint = c.saveSnapshot(0, "A")
					var stats rpc.SessionStats
					if raw := c.run("session-stats", "--json"); json.Unmarshal([]byte(raw), &stats) != nil {
						t.Fatal(raw)
					}
					for _, d := range stats.Details {
						if (d.EventID == first || d.ReviewID == first) && d.SupersededBy != 0 {
							t.Fatal("same source", d)
						}
					}
				}
				cause = c.saveSnapshot(checkpoint, "C")
			} else {
				var reopened rpc.TaskUpdate
				if raw := c.run("task-reopen", "1", "--reason", "Repeat the work", "--json"); json.Unmarshal([]byte(raw), &reopened) != nil || reopened.Version == 0 {
					t.Fatal(raw)
				}
				cause = reopened.Version
			}
			c.reject("stale", "step-finish", attempt, "--outcome", "succeeded")
			c.run("step-finish", attempt, "--outcome", "interrupted")
			assertTrace := func(replacement int64) {
				t.Helper()
				var stats rpc.SessionStats
				if raw := c.run("session-stats", "--json"); json.Unmarshal([]byte(raw), &stats) != nil {
					t.Fatal(raw)
				}
				var decision, attempts int
				for _, d := range stats.Details {
					if d.EventID == replacement && d.SupersededBy != 0 {
						t.Fatal(d)
					}
					if d.EventID == first {
						decision++
						if d.SupersededBy != cause {
							t.Errorf("final decision: got %d, want first cause %d", d.SupersededBy, cause)
						}
					}
					if d.Kind == "step-started" && d.ReviewID == first {
						attempts++
						if d.SupersededBy != cause || d.ElapsedUS == nil || *d.ElapsedUS <= 0 {
							t.Errorf("stale %s: %+v, want first cause %d and elapsed work", d.Stage, d, cause)
						}
					}
				}
				if decision != 1 || attempts != stats.Stages[5].Attempts+stats.Stages[6].Attempts || attempts == 0 {
					t.Fatal(stats.Details)
				}
			}
			assertTrace(0)
			if stage == "source" || stage == "rollover" {
				c.saveSnapshot(cause, "A")
				assertTrace(0)
			} else {
				c.run("task-done", "1")
			}
			c.reject("delivery", "session-review", bindSnapshot(approvalReport, "A"))
			replacement := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
			c.reject("stale", "step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead")
			c.expectNext("step-start", "Apply changes", "4")
			assertTrace(replacement)
		})
	}
}
