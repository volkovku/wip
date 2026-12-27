package main_test

import (
	"strings"
	"testing"
)

func TestTaskCheckpointEvidence(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One\n### Checks\n- Build\n### Criterion 1\nCorrect\n## Task 2 Two\n### Checks\n- Build\n## Task 3 Three")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "Ada")
	const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}`
	criterion := strings.Replace(pass, `"name":"Build"`, `"name":"Inspect","criterion_id":1`, 1)
	check := func(report, outcome, digest string) {
		t.Helper()
		c.run("task-check", "1", bindSnapshot(strings.Replace(report, "passed", outcome, 1), digest))
	}
	check(pass, "passed", "A")
	check(criterion, "passed", "A")
	a := c.saveSnapshot(0, "A")
	b := c.saveSnapshot(a, "B")
	c.reject("Build", "task-done", "1")
	c.reject("source_digest", "task-done", "1")
	c.run("task-check", "1", strings.TrimSuffix(pass, "}")+`,"source_digest":"B"}`)
	c.run("task-check", "1", strings.TrimSuffix(pass, "}")+`,"source_revision":"base"}`)
	c.reject("source revision", "task-check", "1", strings.Replace(bindSnapshot(pass, "B"), "base", "other", 1))
	c.reject("Build", "task-done", "1")
	check(pass, "passed", "B")
	c.reject("criterion_id 1", "task-done", "1")
	check(criterion, "failed", "B")
	check(criterion, "passed", "A")
	c.reject("criterion_id 1 is failed", "task-done", "1")
	check(criterion, "invalidated", "B")
	check(criterion, "passed", "A")
	c.reject("criterion_id 1 is invalidated", "task-done", "1")
	check(criterion, "passed", "B")
	check(pass, "failed", "A")
	check(pass, "invalidated", "A")
	b = c.saveSnapshot(b, "B")
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"actor":"Ada"`) || strings.Count(got, `"outcome":"passed"`) != 2 || strings.Contains(got, `"outcome":"invalidated"`) {
		t.Fatal(got)
	}
	if got := dashboardPage(t, url+"?view=commands", 200, "Build · passed · Ada", "Inspect · passed · Ada"); strings.Contains(got, "Build · invalidated") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "1", "--json"); !strings.Contains(got, `"source_digest":"A"`) || !strings.Contains(got, `"outcome":"invalidated"`) {
		t.Fatal(got)
	}
	a = c.saveSnapshot(b, "A")
	c.reject("Build", "task-done", "1")
	check(pass, "passed", "A")
	c.reject("criterion_id 1", "task-done", "1")
	check(criterion, "passed", "A")
	c.run("task-done", "1")
	c.run("task-check", "2", bindSnapshot(pass, "C"))
	c.reject("Build", "task-done", "2")
	c.saveSnapshot(a, "C")
	c.run("task-done", "2")
	c.run("task-done", "3")
	if got := c.run("task-show", "1", "--json"); !strings.Contains(got, `"status":"closed"`) || strings.Count(got, `"outcome":"passed"`) != 2 {
		t.Fatal(got)
	}
	c.run("task-reopen", "2", "--reason", "Retry")
	c.reject("Build", "task-done", "2")
	c.run("task-check", "2", bindSnapshot(pass, "C"))
	c.run("task-done", "2")
}

func TestTaskInvalidationBeforeCheckpoint(t *testing.T) {
	for _, pending := range []bool{false, true} {
		name := "first"
		if pending {
			name = "pending"
		}
		t.Run(name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 One\n### Checks\n- Build\n### Criterion 1\nCorrect")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}`
			criterion := strings.Replace(pass, `"name":"Build"`, `"name":"Inspect","criterion_id":1`, 1)
			var previous int64
			if pending {
				previous = c.saveSnapshot(0, "A")
				c.run("task-check", "1", bindSnapshot(pass, "A"))
				c.run("task-check", "1", bindSnapshot(criterion, "A"))
			}
			for _, report := range []string{pass, criterion} {
				c.run("task-check", "1", bindSnapshot(report, "B"))
				invalid := strings.Replace(report, "passed", "invalidated", 1)
				if pending {
					c.run("task-check", "1", strings.TrimSuffix(report, "}")+`,"source_digest":"B"}`)
					c.run("task-check", "1", strings.TrimSuffix(report, "}")+`,"source_revision":"base"}`)
					c.run("task-check", "1", report)
					if report == pass {
						invalid = bindSnapshot(invalid, "B")
					} else {
						invalid = strings.TrimSuffix(invalid, "}") + `,"source_digest":"B"}`
					}
				}
				c.run("task-check", "1", invalid)
				c.reject("no current check result to invalidate", "task-check", "1", invalid)
			}
			if pending {
				if got := c.run("task-show", "1", "--json"); strings.Count(got, `"outcome":"passed"`) != 2 {
					t.Fatal(got)
				}
			}
			c.saveSnapshot(previous, "B")
			if got := c.run("task-show", "1", "--json"); strings.Count(got, `"outcome":"invalidated"`) != 2 {
				t.Fatal(got)
			}
			c.reject("Build", "task-done", "1")
			for _, report := range []string{pass, criterion} {
				invalid := strings.Replace(report, "passed", "invalidated", 1)
				for _, duplicate := range []string{invalid, bindSnapshot(invalid, "B"), strings.TrimSuffix(invalid, "}") + `,"source_digest":"B"}`} {
					c.reject("no current check result to invalidate", "task-check", "1", duplicate)
				}
				c.run("task-check", "1", strings.TrimSuffix(report, "}")+`,"source_digest":"B"}`)
			}
			c.reject("Build", "task-done", "1")
			c.run("task-check", "1", bindSnapshot(pass, "B"))
			c.reject("criterion_id 1 is invalidated", "task-done", "1")
			c.run("task-check", "1", bindSnapshot(criterion, "B"))
			c.run("task-done", "1")
		})
	}
}

func TestTaskInvalidationTargetsPriorResult(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One\n### Checks\n- Build\n### Criterion 1\nCorrect")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}`
	criterion := strings.Replace(pass, `"name":"Build"`, `"name":"Inspect","criterion_id":1`, 1)
	c.run("task-check", "1", bindSnapshot(pass, "B"))
	c.run("task-check", "1", bindSnapshot(pass, "A"))
	c.run("task-check", "1", strings.Replace(pass, "passed", "invalidated", 1))
	a := c.saveSnapshot(0, "A")
	c.run("task-check", "1", bindSnapshot(criterion, "A"))
	c.run("task-check", "1", bindSnapshot(criterion, "B"))
	c.run("task-check", "1", strings.Replace(criterion, "passed", "invalidated", 1))
	c.run("task-check", "1", bindSnapshot(pass, "B"))
	c.saveSnapshot(a, "B")
	c.run("task-done", "1")
}
