package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionStatsCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	defer output(t, cmd("server-stop"))
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "reader", "--issue", "private prompt", "--branch", "main", "--working-tree", "/missing")))
	for _, args := range [][]string{{}, {"--session-id", "bad"}, {"--session-id", id, "--unknown"}} {
		c := cmd(append([]string{"session-stats", "--json"}, args...)...)
		if out, err := c.Output(); err == nil || len(out) != 0 || c.ProcessState.ExitCode() != 2 {
			t.Fatal(args, out, err)
		}
	}
	failure(t, cmd("session-stats", "--session-id", "51a935b3-1f24-4832-92e4-712ce2504917"), "session not found")
	c := func(args ...string) string { return output(t, cmd(append(args, "--session-id", id)...)) }
	before := c("session-history", "--json")
	for range 2 {
		raw := c("session-stats", "--json")
		var stats rpc.SessionStats
		if err := json.Unmarshal([]byte(raw), &stats); err != nil || stats.Coverage != "missing" || stats.ActiveUS != nil || strings.Contains(raw, "private") {
			t.Fatal(raw, err)
		}
	}
	if got := c("session-stats"); !strings.Contains(got, "Active work") || !strings.Contains(got, "unknown") {
		t.Fatal(got)
	}
	if got := c("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	var history rpc.History
	if err := json.Unmarshal([]byte(c("session-history", "--commands", "--json")), &history); err != nil || history.Commands == nil || history.Commands.Other.ByCommand["session-stats"] != 4 || history.Commands.Work.ByCommand["session-stats"] != 0 {
		t.Fatal(history, err)
	}
}

func TestSessionStatsReview(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Full review #1")
	first := c.startRound(3, "Full review #1")
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", "2", "--summary", "Fix focus")
	c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", "1", "--summary", "Fix list")
	c.run("step-start", "Fix focus", "--review-task", "4", "--actor", "tdd")
	report := c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.run("correction-check", correctionPass(decision, 1, "first"))
	step := strings.TrimSpace(c.run("step-start", "Final testing #2"))
	c.run("session-verify", strings.Replace(suite, `"source_digest":"A"`, `"source_digest":"B"`, 1))
	c.run("step-finish", step, "--outcome", "succeeded")
	c.run("task-add", "--review-task", "--summary", "Full review #2")
	c.startRound(6, "Full review #2")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"), "--delivery", "/missing/private")
	c.run("step-start", "Apply changes", "--delivery-task", "7", "--actor", "lead")
	var stats rpc.SessionStats
	if raw := c.run("session-stats", "--json"); json.Unmarshal([]byte(raw), &stats) != nil || strings.Contains(raw, "/missing/private") || stats.Counts.Reviews != 2 || stats.Counts.Findings != 2 || stats.Counts.Untimed != 0 || stats.Counts.Attempts != 9 || stats.Counts.Retries != 0 || stats.Stages[4].Attempts != 2 || stats.Stages[5].Attempts != 1 || stats.Stages[2].Attempts != 3 {
		t.Fatal(raw)
	}
	var linked, review bool
	for _, d := range stats.Details {
		if d.StepID == first && d.Stage == "independent_review" && d.ReportEventID == decision {
			review = true
		}
		if d.ReportEventID == report && d.Stage == "corrections" && d.Finding == 2 && d.ReviewID == decision && d.ElapsedUS != nil && *d.ElapsedUS >= 1000000 {
			linked = true
		}
	}
	if !linked || !review {
		t.Fatal(stats.Details)
	}
	if got := c.run("session-stats"); !strings.Contains(got, "Independent review") || !strings.Contains(got, "Shared time subtracted") || !strings.Contains(got, "non-additive") || !strings.Contains(got, "Report event #") || !strings.Contains(got, "Round #2") || !strings.Contains(got, "Superseded by event #") {
		t.Fatal(got)
	}
}

func TestSessionStatsPages(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	for _, args := range [][]string{{"--page", "0"}, {"--page", "-1"}, {"--page", "1", "--page", "2"}, {"--page", ""}, {"--stage", ""}, {"--stage", "bad"}, {"--stage", "transfer", "--stage", "unclassified"}} {
		cmd := c.cmd(append([]string{"session-stats", "--session-id", c.id, "--json"}, args...)...)
		if out, err := cmd.Output(); err == nil || len(out) != 0 || cmd.ProcessState.ExitCode() != 2 {
			t.Fatal(args, err, string(out))
		}
	}
	c.run("plan-approve", "--revision", "1")
	c.run("task-check", "1", strings.Replace(earlyPass, "passed", "failed", 1))
	c.run("task-check", "1", earlyPass)
	c.reject("version", "task-done", "1", "--if-version", "1")
	var stats rpc.SessionStats
	raw := c.run("session-stats", "--stage", "focused_checks", "--page", "1", "--json")
	if err := json.Unmarshal([]byte(raw), &stats); err != nil || stats.Page.Total != 2 || len(stats.Details) != 2 || stats.Counts.Failures != 1 || stats.Counts.Retries != 1 || stats.Commands.Scopes[1].Count != 7 {
		t.Fatal(raw, err)
	}
	if got := c.run("session-stats", "--page", "2", "--stage", "focused_checks"); !strings.Contains(got, "Page 2") || !strings.Contains(got, "--page 1") || !strings.Contains(got, "session-stats") {
		t.Fatal(got)
	}
}

func TestSessionStatsDashboard(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	url := c.answerOrigin() + "/dashboard/session/" + c.id
	c.run("plan-approve", "--revision", "1")
	c.run("task-check", "1", strings.Replace(earlyPass, "passed", "failed", 1))
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
	var stats rpc.SessionStats
	if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil || stats.ActiveUS == nil {
		t.Fatal(err)
	}
	if text := c.run("session-stats"); !strings.Contains(text, "Retry of") || !strings.Contains(text, "Task #1") || !strings.Contains(text, "Event #") {
		t.Fatal(text)
	}
	dashboardPage(t, url, 200, `href="/dashboard/session/`+c.id+`/stats">Statistics`)
	dashboardPage(t, url+"/stats", 200, fmt.Sprintf(`id="stats-active" data-us="%d"`, *stats.ActiveUS), fmt.Sprintf(`id="stats-wall" data-us="%d"`, stats.WallUS), "Back to Session", "partial", "Retry of", "CLI activity")
	dashboardPage(t, url+"/stats?stage=focused_checks", 200, "failed", "passed", "Retry of")
	var history rpc.History
	if err := json.Unmarshal([]byte(c.run("session-history", "--commands", "--json")), &history); err != nil || history.Commands.Other.ByCommand["session-stats"] != 2 || history.Commands.Other.Count != 2 {
		t.Fatal(err, history.Commands)
	}
}

func TestSessionStatsInvalidationLinks(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One\n### Checks\n- Build\n### Criterion 1\nCorrect")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	check := func(name, outcome, digest string, criterion bool) int64 {
		t.Helper()
		report := fmt.Sprintf(`{"reporter":"Ada","revision":1,"name":%q,"outcome":%q,"started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"`, name, outcome)
		if criterion {
			report += `,"criterion_id":1`
		}
		switch digest {
		case "":
			report += "}"
		case "partial":
			report += `,"source_digest":"B"}`
		default:
			report = bindSnapshot(report+"}", digest)
		}
		return c.reviewEvent("task-check", "1", report)
	}
	first := check("Build", "passed", "A", false)
	criterion := check("Build", "failed", "A", true)
	snapshot := c.saveSnapshot(0, "A")
	late := check("Build", "failed", "B", false)
	partial := check("Build", "passed", "partial", false)
	currentInvalid := check("Build", "invalidated", "A", false)
	criterionInvalid := check("Renamed", "invalidated", "", true)
	lateInvalid := check("Build", "invalidated", "partial", false)
	fresh := check("Build", "passed", "B", false)
	c.saveSnapshot(snapshot, "B")
	lateCurrent := check("Build", "invalidated", "", false)
	var stats rpc.SessionStats
	if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
		t.Fatal(err)
	}
	details := map[int64]rpc.StatsDetail{}
	for _, event := range stats.Details {
		details[event.EventID] = event
	}
	for id, want := range map[int64]int64{first: currentInvalid, criterion: criterionInvalid, late: 0, partial: lateInvalid, fresh: lateCurrent} {
		if got := details[id].InvalidatedBy; got != want {
			t.Errorf("event %d invalidated by %d, want %d", id, got, want)
		}
	}
	if details[fresh].RetryOf != 0 || details[late].RetryOf != 0 || stats.Counts.Attempts != 5 || stats.Counts.Failures != 2 {
		t.Fatal(stats.Counts, details)
	}
}

func TestSessionStatsInvalidationBeforeCheckpoint(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	report := strings.Replace(earlyPass, `"source_digest":"A"`, `"source_digest":"B"`, 1)
	first := c.reviewEvent("task-check", "1", report)
	second := c.reviewEvent("task-check", "1", earlyPass)
	invalidation := c.reviewEvent("task-check", "1", strings.Replace(report, "passed", "invalidated", 1))
	c.saveSnapshot(0, "A")
	var stats rpc.SessionStats
	if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
		t.Fatal(err)
	}
	for _, event := range stats.Details {
		if event.EventID == first && event.InvalidatedBy != 0 || event.EventID == second && event.InvalidatedBy != invalidation {
			t.Fatal(event)
		}
	}
}

func TestSessionStatsSupersededSteps(t *testing.T) {
	for _, kind := range []string{"task-reopened", "session-verify", "manual"} {
		t.Run(kind, func(t *testing.T) {
			c := reviewSetup(t)
			defer output(t, c.cmd("server-stop"))
			if kind == "session-verify" {
				c.run("task-done", "2")
				c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
			} else {
				c.reviewEvent("task-review", "1", earlyRequest)
			}
			c.run("task-add", "--review-task", "--summary", "Review")
			step := c.startRound(3, "Review")
			switch kind {
			case "task-reopened":
				c.run("task-reopen", "1", "--reason", "Repeat checks")
			case "session-verify":
				c.run("session-verify", strings.NewReplacer("./ui", "./...", `"A"`, `"B"`).Replace(earlyPass))
			case "manual":
				c.run("step-finish", fmt.Sprint(step), "--outcome", "interrupted")
			}
			var history rpc.History
			if err := json.Unmarshal([]byte(c.run("session-history", "--json")), &history); err != nil {
				t.Fatal(err)
			}
			var finish, trigger int64
			for _, event := range history.Events {
				if event.StepID != nil && *event.StepID == step && event.Kind == "step-finished" {
					finish = event.ID
				}
				if event.Kind == kind {
					trigger = event.ID
				}
			}
			if finish == 0 || kind != "manual" && (trigger == 0 || trigger >= finish) {
				t.Fatal(finish, trigger)
			}
			var stats rpc.SessionStats
			if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
				t.Fatal(err)
			}
			for _, d := range stats.Details {
				if d.Kind == "step-started" && d.StepID == step {
					if d.SupersededBy != trigger || d.FinishEventID != finish || !d.ObservedEnd || d.Outcome != "interrupted" {
						t.Fatal(d, trigger, finish)
					}
					return
				}
			}
			t.Fatal("missing review attempt")
		})
	}
}

func TestSessionStatsInvalidationSession(t *testing.T) {
	for _, tc := range []struct{ name, partial, invalid string }{
		{"missing pair", "", ""},
		{"base only", `,"source_revision":"base"`, `,"source_digest":"B"`},
		{"digest only", `,"source_digest":"B"`, `,"source_revision":"base"`},
		{"full pair", `,"source_revision":"base","source_digest":"B"`, `,"source_revision":"base","source_digest":"B"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			c.saveSnapshot(0, "B")
			const report = `{"reporter":"Ada","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"`
			pass := bindSnapshot(report+"}", "B")
			first := c.reviewEvent("session-verify", pass)
			failed := c.reviewEvent("session-verify", strings.Replace(report, "passed", "failed", 1)+tc.partial+"}")
			late := c.reviewEvent("session-verify", bindSnapshot(report+"}", "C"))
			invalidation := c.reviewEvent("session-verify", strings.Replace(report, "passed", "invalidated", 1)+tc.invalid+"}")
			retry := c.reviewEvent("session-verify", pass)
			var stats rpc.SessionStats
			if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
				t.Fatal(err)
			}
			details := map[int64]rpc.StatsDetail{}
			for _, d := range stats.Details {
				details[d.EventID] = d
			}
			if details[failed].InvalidatedBy != invalidation || details[first].InvalidatedBy != 0 || details[late].InvalidatedBy != 0 || details[retry].RetryOf != 0 || stats.Counts.Retries != 0 {
				t.Fatal(details[failed], details[first], details[late], details[retry], stats.Counts)
			}
		})
	}
	for _, tc := range []struct {
		name, fields, invalidation             string
		beforeCheckpoint, repeat, marked, late bool
	}{
		{name: "return to A"},
		{name: "return with base only", fields: `,"source_revision":"base"`, invalidation: `,"source_digest":"A"`, late: true},
		{name: "repeated checkpoint", repeat: true, late: true},
		{name: "marked blank digest", marked: true, fields: `,"source_digest":"\t"`},
		{name: "before first checkpoint", beforeCheckpoint: true},
		{name: "digest only before first checkpoint", beforeCheckpoint: true, fields: `,"source_digest":"C"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			const report = `{"reporter":"Ada","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"`
			pass := bindSnapshot(report+"}", "A")
			first := c.reviewEvent("session-verify", pass)
			if tc.marked {
				c.run("task-add", "--review-task", "--summary", "Review #1")
			}
			var checkpoint int64
			if tc.beforeCheckpoint {
				c.run("session-verify", bindSnapshot(strings.Replace(report, "Suite", "Other", 1)+"}", "B"))
			} else {
				checkpoint = c.saveSnapshot(c.saveSnapshot(0, "A"), "B")
				if tc.repeat {
					checkpoint = c.saveSnapshot(checkpoint, "B")
				}
			}
			failed := c.reviewEvent("session-verify", strings.Replace(report, "passed", "failed", 1)+tc.fields+"}")
			var late int64
			if tc.late {
				// This complete A was late on B and cannot hide the failure.
				late = c.reviewEvent("session-verify", pass)
			}
			checkpoint = c.saveSnapshot(checkpoint, "A")
			if tc.repeat {
				c.saveSnapshot(checkpoint, "A")
			}
			invalidation := c.reviewEvent("session-verify", strings.Replace(report, "passed", "invalidated", 1)+tc.invalidation+"}")
			next := c.reviewEvent("session-verify", pass)
			var stats rpc.SessionStats
			if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
				t.Fatal(err)
			}
			details := map[int64]rpc.StatsDetail{}
			for _, d := range stats.Details {
				details[d.EventID] = d
			}
			if details[failed].InvalidatedBy != invalidation || details[first].InvalidatedBy != 0 || details[late].InvalidatedBy != 0 || details[next].RetryOf != 0 || stats.Counts.Retries != 0 {
				t.Fatal(details[failed], details[first], details[late], details[next], stats.Counts)
			}
		})
	}
	t.Run("task boundary on source return", func(t *testing.T) {
		c := newEditor(t, "# Goal\n## Task 1 One")
		defer output(t, c.cmd("server-stop"))
		c.run("plan-approve", "--revision", "1")
		checkpoint := c.saveSnapshot(c.saveSnapshot(0, "A"), "B")
		old := c.reviewEvent("task-check", "1", earlyPass)
		c.saveSnapshot(checkpoint, "A")
		invalid := strings.Replace(earlyPass, "passed", "invalidated", 1)
		c.reject("", "task-check", "1", invalid)
		current := c.reviewEvent("task-check", "1", earlyPass)
		invalidation := c.reviewEvent("task-check", "1", invalid)
		var stats rpc.SessionStats
		if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
			t.Fatal(err)
		}
		for _, d := range stats.Details {
			if d.EventID == old && d.InvalidatedBy != 0 || d.EventID == current && d.InvalidatedBy != invalidation {
				t.Fatal(d)
			}
		}
	})
	t.Run("checkpoint", func(t *testing.T) {
		c := newEditor(t, "# Goal\n## Task 1 One")
		defer output(t, c.cmd("server-stop"))
		c.run("plan-approve", "--revision", "1")
		c.run("task-done", "1")
		first := c.reviewEvent("session-verify", earlyPass)
		c.saveSnapshot(0, "A")
		failed := strings.NewReplacer(`"A"`, `"B"`, "passed", "failed").Replace(earlyPass)
		late := c.reviewEvent("session-verify", failed)
		invalidation := c.reviewEvent("session-verify", strings.Replace(earlyPass, "passed", "invalidated", 1))
		retry := c.reviewEvent("session-verify", strings.Replace(failed, "failed", "passed", 1))
		var stats rpc.SessionStats
		if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
			t.Fatal(err)
		}
		details := map[int64]rpc.StatsDetail{}
		for _, event := range stats.Details {
			details[event.EventID] = event
		}
		if details[first].InvalidatedBy != invalidation || details[late].InvalidatedBy != 0 || details[retry].RetryOf != late || stats.Counts.Retries != 1 {
			t.Fatal(details)
		}
	})
	for _, anchor := range []string{"checkpoint", "no checkpoint", "pending different base", "pending different digest", "pending blank base", "pending missing base"} {
		t.Run("correction after "+anchor, func(t *testing.T) {
			c := newEditor(t, "# Keep links\n## Checks\n- Build\n## Task 1 Link handling\n")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			if anchor == "checkpoint" {
				c.saveSnapshot(0, "A")
			}
			const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:09Z"}`
			pending := strings.HasPrefix(anchor, "pending")
			other := strings.Replace(pass, "Build", "Other", 1)
			if pending {
				c.run("session-verify", other)
			}
			first := c.reviewEvent("session-verify", bindSnapshot(pass, "A"))
			decision := c.reviewEvent("session-review", `{"reporter":"Ben","revision":1,"decision":"changes_requested","findings":["Clear a hidden link"],"source_revision":"base","source_digest":"A"}`)
			c.run("correction-add", fmt.Sprintf(`{"reporter":"Ben","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"hidden link","check":"Resize"}]}`, decision))
			c.run("correction-check", fmt.Sprintf(`{"reporter":"Ada","revision":1,"review_id":%d,"finding":1,"name":"Resize","outcome":"passed","started_at":"2026-12-27T09:10:00Z","finished_at":"2026-12-27T09:10:01Z","source_revision":"base","source_digest":"B"}`, decision))
			c.expectNext("verify")
			current := c.reviewEvent("session-verify", bindSnapshot(pass, "B"))
			lateReport := bindSnapshot(pass, "A")
			switch anchor {
			case "pending different base":
				lateReport = strings.Replace(bindSnapshot(pass, "B"), "base", "other", 1)
			case "pending blank base":
				lateReport = strings.Replace(bindSnapshot(pass, "B"), "base", "", 1)
			case "pending missing base":
				lateReport = strings.Replace(bindSnapshot(pass, "B"), `,"source_revision":"base"`, "", 1)
			}
			late := c.reviewEvent("session-verify", lateReport)
			if pending {
				c.saveSnapshot(0, "B")
				// The earlier report was source-free but predates the final correction.
				c.reject("", "session-verify", strings.Replace(other, "passed", "invalidated", 1))
			}
			invalidation := c.reviewEvent("session-verify", strings.Replace(pass, "passed", "invalidated", 1))
			c.expectNext("verify")
			var stats rpc.SessionStats
			if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
				t.Fatal(err)
			}
			links := map[int64]int64{}
			for _, event := range stats.Details {
				if event.Kind == "session-verify" {
					links[event.EventID] = event.InvalidatedBy
				}
			}
			target := current
			if anchor == "no checkpoint" || anchor == "pending missing base" {
				target = late
			}
			if links[first] != 0 || links[target] != invalidation || target == current && links[late] != 0 || target == late && links[current] != 0 {
				t.Fatal(links)
			}
		})
	}
}
