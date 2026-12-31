package main_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func testingReport(name, source, outcome string, step int64) string {
	report := fmt.Sprintf(`{"reporter":"tdd","revision":1,"name":%q,"outcome":%q,"started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":"base","source_digest":%q`, name, outcome, source)
	if step != 0 {
		report += fmt.Sprintf(`,"testing_step_id":%d`, step)
	}
	return report + "}"
}

func (c editorCLI) testingCorrections(source string, first int) int64 {
	c.t.Helper()
	c.run("task-add", "--review-task", "--summary", fmt.Sprintf("Review #%d", first))
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, source))
	c.reviewEvent("correction-add", reviewBatch(decision))
	for _, fix := range []struct {
		finding int
		name    string
	}{{2, "second"}, {1, "first"}} {
		c.run("task-add", "--review-task", "--summary", fix.name, "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(fix.finding))
		report := correctionPass(decision, fix.finding, fix.name)
		if first == 2 {
			report = strings.Replace(report, `"B"`, `"C"`, 1)
		}
		c.reviewEvent("correction-check", report)
	}
	return decision
}

func testingSetup(t *testing.T) (editorCLI, int64) {
	t.Helper()
	c := newEditor(t, "# Goal\n## Checks\n- Build\n- Browser\n## Task 1 Final testing #1")
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "tdd")
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "A", "passed", 0))
	}
	c.run("task-done", "1", "--actor", "tdd")
	return c, c.testingCorrections("A", 1)
}

func (c editorCLI) registerTesting(decision int64) rpc.EditResult {
	c.t.Helper()
	var result rpc.EditResult
	raw := c.run("task-add", "--testing-task", "--review-id", fmt.Sprint(decision), "--json")
	if err := json.Unmarshal([]byte(raw), &result); err != nil || !result.TestingTask || result.Testing == nil || result.Testing.ReviewID != decision || result.Revision != 1 || result.Approval != "approved" {
		c.t.Fatal(raw, err)
	}
	return result
}

func TestTestingRoundRegistrationAndEvidence(t *testing.T) {
	c, decision := testingSetup(t)
	plan := c.run("plan-export", "--revision", "1")
	c.expectNext("verify")
	c.reject("", "task-add", "--testing-task", "--review-id", fmt.Sprint(decision-1))
	c.run("session-verify", testingReport("Build", "B", "passed", 0))
	result := c.registerTesting(decision)
	if result.TaskID != 5 || result.Testing.Round != 2 || result.Testing.Source != (rpc.Source{Revision: "base", Digest: "B"}) || result.Summary != "Final testing #2" {
		t.Fatal(result)
	}
	c.reject("", "task-add", "--testing-task", "--review-id", fmt.Sprint(decision))
	c.reject("", "task-done", "5")
	c.reject("", "task-start", "5")
	c.reject("", "step-start", result.Summary, "--task-id", "5")
	c.expectNext("step-start", `"testing_task":`, `"task_id":5`, `"total":5`, `"completed":4`)
	step := c.namedStart(result.Summary, "--testing-task", "5", "--actor", "tdd")
	c.reject("", "step-start", result.Summary, "--testing-task", "5", "--actor", "tdd")
	c.expectNext("verify", fmt.Sprintf(`"step_id":%d`, step))
	var ctx rpc.SessionContext
	raw := c.run("session-context", "--view", "verify", "--json")
	if err := json.Unmarshal([]byte(raw), &ctx); err != nil || ctx.Task == nil || ctx.Task.TaskID != 5 || ctx.Task.Claim != nil || ctx.Task.Testing == nil || ctx.Task.Testing.Attempt == nil || ctx.Task.Testing.Attempt.StepID != step || ctx.Checks.Pending != 2 {
		t.Fatal(raw, err)
	}
	finish := []string{"step-finish", fmt.Sprint(step), "--outcome", "succeeded"}
	c.reject("", finish...)
	for _, bad := range []string{testingReport("Build", "B", "passed", 0), testingReport("Build", "B", "passed", step+1), testingReport("Build", "A", "passed", step), strings.Replace(testingReport("Build", "B", "passed", step), `"revision":1`, `"revision":2`, 1)} {
		c.reject("", "session-verify", bad)
	}
	c.run("session-verify", testingReport("Build", "B", "passed", step))
	c.run("session-verify", testingReport("Browser", "B", "failed", step))
	c.reject("", finish...)
	c.run("session-verify", testingReport("Browser", "B", "passed", step))
	c.run("session-verify", testingReport("Build", "B", "invalidated", step))
	c.reject("", finish...)
	c.run("session-verify", testingReport("Build", "B", "passed", step))
	c.expectNext("step-finish", `"testing_task":`)
	c.reject("", "session-review", bindSnapshot(approvalReport, "B"))
	c.run(finish...)
	c.reject("", finish...)
	c.expectNext("review", `"completed":5`)
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
	export := c.exportSession()
	if len(export.Tasks) != 6 || export.Tasks[4].Status != "closed" || export.Tasks[4].Testing == nil || export.Tasks[5].Summary != "Review #2" || plan != c.run("plan-export", "--revision", "1") || strings.Contains(export.Plan.Markdown, result.Summary) {
		t.Fatal(export)
	}
	if history := c.run("session-history", "--json"); strings.Count(history, `"kind":"testing-task-added"`) != 1 || !strings.Contains(history, fmt.Sprintf(`"testing_step_id":%d`, step)) {
		t.Fatal(history)
	}
}

func TestTestingRoundRecovery(t *testing.T) {
	c, decision := testingSetup(t)
	c.expectNext("verify", fmt.Sprintf("--testing-task --review-id %d", decision))
	legacy := c.namedStart("Final testing #2")
	c.run("step-finish", fmt.Sprint(legacy), "--outcome", "succeeded")
	r := c.registerTesting(decision)
	start := func() int64 { return c.namedStart(r.Summary, "--testing-task", fmt.Sprint(r.TaskID), "--actor", "tdd") }
	first := start()
	c.run("session-verify", testingReport("Build", "B", "passed", first))
	c.run("session-verify", testingReport("Browser", "B", "failed", first))
	c.run("step-finish", fmt.Sprint(first), "--outcome", "failed")
	c.expectNext("step-start", `"task_id":5`, `"outcome":"failed"`)
	c.run("session-pause", "--reason", "Wait")
	c.reject("", "step-start", r.Summary, "--testing-task", "5", "--actor", "tdd")
	c.run("session-resume")
	retry := start()
	c.reject("", "step-finish", fmt.Sprint(first), "--outcome", "succeeded")
	c.reject("", "session-verify", testingReport("Browser", "B", "passed", first))
	c.run("session-verify", testingReport("Browser", "B", "passed", retry))
	c.expectNext("step-finish", fmt.Sprintf(`"step_id":%d`, retry))
	before := c.run("session-context", "--view", "verify", "--json")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if got := c.run("session-context", "--view", "verify", "--json"); got != before || strings.Count(got, `"name":"Final testing #2"`) != 1 {
		t.Fatal(got)
	}
	finish := []string{"step-finish", fmt.Sprint(retry), "--outcome", "succeeded"}
	c.run("plan-draft")
	c.expectNext("draft-decision", `"testing_task":`)
	c.reject("", "session-review", bindSnapshot(approvalReport, "B"))
	c.reject("", finish...)
	c.run("plan-discard", "--revision", "2")
	c.run("session-pause", "--reason", "Wait")
	c.reject("", finish...)
	c.run("session-resume")
	const blocker = `{"reporter":"tdd","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"Wait"}`
	cp := c.reviewEvent("checkpoint-set", blocker)
	c.expectNext("blocked")
	c.reject("", finish...)
	c.saveSnapshot(cp, "B")
	c.run(finish...)
	c.expectNext("review")
	c.run("session-verify", testingReport("Build", "B", "invalidated", 0))
	c.expectNext("step-start", `"task_id":5`)
	retry = start()
	c.run("session-verify", testingReport("Build", "B", "passed", retry))
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	r = c.registerTesting(c.testingCorrections("B", 2))
	if r.TaskID != 9 || r.Testing.Round != 3 || r.Testing.Digest != "C" {
		t.Fatal(r)
	}
	retry = start()
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "C", "passed", retry))
	}
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	c.expectNext("review", `"completed":9`, `"total":9`)
	report := c.exportSession()
	if len(report.Tasks) != 9 || report.Tasks[4].Summary != "Final testing #2" || report.Tasks[8].Summary != "Final testing #3" || report.Tasks[8].Testing.Attempt.StepID != retry {
		t.Fatal(report.Tasks)
	}
}

func TestTestingRoundSupersession(t *testing.T) {
	for _, change := range []string{"source", "reopen", "revision"} {
		t.Run(change, func(t *testing.T) {
			c, decision := testingSetup(t)
			r := c.registerTesting(decision)
			step := c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
			c.run("session-verify", testingReport("Build", "B", "passed", step))
			switch change {
			case "source":
				cp := c.saveSnapshot(0, "C")
				c.saveSnapshot(cp, "B")
				c.expectNext("verify", `"completed":5`)
				r = c.registerTesting(decision)
				if r.TaskID != 6 || r.Testing.Round != 3 || r.Testing.Digest != "B" {
					t.Fatal(r)
				}
				c.namedStart(r.Summary, "--testing-task", "6", "--actor", "tdd")
			case "reopen":
				c.run("task-reopen", "1", "--reason", "Repeat")
				c.run("task-done", "1")
				c.expectNext("verify")
				c.reject("", "task-add", "--testing-task", "--review-id", fmt.Sprint(decision))
			case "revision":
				c.run("plan-draft")
				c.run("plan-approve", "--revision", "2")
			}
			c.reject("", "step-finish", fmt.Sprint(step), "--outcome", "succeeded")
			c.reject("", "session-verify", testingReport("Browser", "B", "passed", step))
			history := c.run("session-history", "5", "--json")
			if strings.Count(history, `"kind":"testing-task-superseded"`) != 1 || strings.Count(history, `"kind":"step-finished"`) != 1 || !strings.Contains(history, `"outcome":"interrupted"`) {
				t.Fatal(history)
			}
			if change != "revision" && !strings.Contains(c.run("task-show", "5", "--json"), `"superseded":true`) {
				t.Fatal("Missing supersession")
			}
		})
	}
}

func TestTestingRoundViews(t *testing.T) {
	c, decision := testingSetup(t)
	r := c.registerTesting(decision)
	check := func(status string, step int64, outcome string) {
		t.Helper()
		expected := "[testing] Final testing #2"
		for _, args := range [][]string{{"task-list"}, {"task-show", "5"}, {"session-context", "--view", "verify", "--task-id", "5"}, {"session-export"}} {
			got := c.run(args...)
			if !strings.Contains(got, expected) || !strings.Contains(got, status) || step != 0 && !strings.Contains(got, fmt.Sprintf("tdd · step %d", step)) || !strings.Contains(got, outcome) {
				t.Fatalf("%v: %s", args, got)
			}
		}
		if status != "closed" {
			for _, cmd := range []string{"session-next", "session-status"} {
				got := c.run(cmd)
				if !strings.Contains(got, expected) || !strings.Contains(got, status) || step != 0 && !strings.Contains(got, fmt.Sprintf("tdd · step %d", step)) {
					t.Fatal(got)
				}
			}
		}
		report := c.exportSession()
		task := report.Tasks[4]
		if task.Status != status || task.Testing == nil || task.Testing.ReviewID != decision || task.Testing.Digest != "B" || task.Claim != nil || task.Work != nil && (task.Work.RunningSince != "") != (status == "active") {
			t.Fatal(task)
		}
		if step != 0 && (task.Work == nil || task.Testing.Attempt.StepID != step || task.Testing.Attempt.Outcome != outcome) {
			t.Fatal(task)
		}
		if status != "closed" && (report.Next.TestingTask == nil || report.Next.TestingTask.TaskID != 5 || (report.Next.TestingTask.Work == nil) != (task.Work == nil)) {
			t.Fatal(report.Next)
		}
	}
	check("open", 0, "")
	first := c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
	check("active", first, "")
	c.run("step-finish", fmt.Sprint(first), "--outcome", "failed")
	check("open", first, "failed")
	retry := c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
	check("active", retry, "")
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "B", "passed", retry))
	}
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	check("closed", retry, "succeeded")
	report := c.exportSession()
	attempts := report.Tasks[4].TestingAttempts
	if len(attempts) != 2 || attempts[0].Outcome != "failed" || attempts[0].StepID != first || attempts[1].StepID != retry || attempts[1].Outcome != "succeeded" {
		t.Fatal(attempts)
	}
	history := c.namedHistory("5")
	if len(history.Events) != 5 || history.Events[0].Testing == nil || history.Events[0].Testing.Round != 2 || history.Events[0].Testing.ReviewID != decision {
		t.Fatal(history)
	}
	if got := c.run("session-history"); !strings.Contains(got, fmt.Sprintf("Testing step #%d", retry)) || !strings.Contains(got, r.Summary) {
		t.Fatal(got)
	}
	if got := c.run("session-export"); !strings.Contains(got, fmt.Sprintf("Testing step #%d", retry)) || !strings.Contains(got, fmt.Sprintf("Step %d · failed", first)) {
		t.Fatal(got)
	}
	if got := c.run("session-context", "--view", "verify", "--json"); strings.Contains(got, `"name":"Final testing #2"`) {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "1"); strings.Contains(got, r.Summary) {
		t.Fatal(got)
	}
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	dashboardPage(t, url, 200, "[testing] Final testing #2", fmt.Sprintf("tdd · step %d succeeded", retry), "failed")
	dashboardPage(t, url+"/activity", 200, r.Summary, fmt.Sprintf("Testing step #%d", retry), "failed")
}

func TestTestingRoundReviewInterruption(t *testing.T) {
	c, decision := testingSetup(t)
	r := c.registerTesting(decision)
	start := func() int64 { return c.namedStart(r.Summary, "--testing-task", fmt.Sprint(r.TaskID), "--actor", "tdd") }
	first := start()
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "B", "passed", first))
	}
	c.run("step-finish", fmt.Sprint(first), "--outcome", "succeeded")
	marker := strings.TrimSpace(c.run("task-add", "--review-task", "--summary", "Review #2"))
	review := c.namedStart("Review #2", "--review-task", marker, "--actor", "review")
	c.run("session-verify", testingReport("Build", "B", "invalidated", 0))
	c.expectNext("step-start", `"testing_task":`)
	c.reject("", "session-review", bindSnapshot(approvalReport, "B"))
	retry := start()
	c.expectNext("verify", `"testing_task":`)
	for _, view := range []string{"verify", "review", "task", "delivery"} {
		got := c.context("--view", view)
		if got.TestingTask == nil || got.Task == nil || got.Task.TaskID != r.TaskID || got.ReviewTaskID != 0 || got.Task.Testing.Attempt.StepID != retry {
			t.Fatal(view, got)
		}
	}
	if got := c.context("--view", "verify", "--task-id", marker); got.Task == nil || got.Task.ReviewAttempt == nil || got.Task.ReviewAttempt.StepID != review || got.Task.ReviewAttempt.Outcome != "interrupted" || got.TestingTask == nil || got.ReviewTaskID != 0 {
		t.Fatal(got)
	}
	var status rpc.SessionStatus
	if err := json.Unmarshal([]byte(c.run("session-status", "--json")), &status); err != nil || status.Workflow.TestingTask == nil || status.Workflow.ReviewTaskID != 0 {
		t.Fatal(status, err)
	}
	if next := c.exportSession().Next; next.TestingTask == nil || next.ReviewTaskID != 0 {
		t.Fatal(next)
	}
	c.run("session-verify", testingReport("Build", "B", "passed", retry))
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	c.expectNext("review", `"review_task_id":`+marker)
	c.reject("", "session-review", bindSnapshot(approvalReport, "B"))
	c.namedStart("Review #2", "--review-task", marker, "--actor", "review")
	c.run("session-review", bindSnapshot(approvalReport, "B"))
}

func TestTestingRoundLongSource(t *testing.T) {
	for _, source := range []string{strings.Repeat("x", 9100), strings.Repeat("<&>界", 2200)} {
		c, decision := testingSetup(t)
		c.saveSnapshot(0, source)
		r := c.registerTesting(decision)
		c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
		var status rpc.SessionStatus
		if err := json.Unmarshal([]byte(c.run("session-status", "--json")), &status); err != nil || status.Workflow.TestingTask == nil || !slices.Contains(status.Workflow.Truncated, "testing_task.testing.source_digest") || len(status.Workflow.TestingTask.Testing.Digest) > 260 {
			t.Fatal(err, status.Workflow.Truncated)
		}
		got := c.context("--view", "verify")
		for _, field := range []string{"source.source_digest", "testing_task.testing.source_digest", "task.testing.source_digest"} {
			if !slices.Contains(got.Truncated, field) {
				t.Fatal(got.Truncated)
			}
		}
		if got.TestingTask.Testing.Digest != got.Task.Testing.Digest || got.Task.Testing.Digest != got.Source.Digest || len(got.Task.Testing.Digest) > 260 {
			t.Fatal("Inconsistent source abbreviation")
		}
		if got := c.context("--task-id", "1"); got.TestingTask == nil || !slices.Contains(got.Truncated, "testing_task.testing.source_digest") || slices.Contains(got.Truncated, "task.testing.source_digest") {
			t.Fatal(got.Truncated)
		}
		var task rpc.TaskDetail
		if err := json.Unmarshal([]byte(c.run("task-show", "5", "--json")), &task); err != nil || task.Testing == nil || task.Testing.Digest != source {
			t.Fatal(err, "Missing full testing source")
		}
		if next := c.exportSession().Next; next.TestingTask.Testing.Digest != source {
			t.Fatal("Export lost the source")
		}
	}
}

func TestTestingRoundEscapedPause(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Build\n## Task 1 Final testing #1")
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	source := strings.Repeat("&", 256)
	bind := func(report string) string { return strings.Replace(report, `"base"`, fmt.Sprintf("%q", source), 1) }
	c.run("session-verify", bind(testingReport("Build", "A", "passed", 0)))
	decision := c.reviewEvent("session-review", bind(bindSnapshot(changesReport, "A")))
	c.run("correction-add", reviewBatch(decision))
	for _, fix := range []struct {
		number int
		name   string
	}{{2, "second"}, {1, "first"}} {
		c.run("correction-check", bind(strings.Replace(correctionPass(decision, fix.number, fix.name), `"B"`, fmt.Sprintf("%q", source), 1)))
	}
	r := c.registerTesting(decision)
	step := c.namedStart(r.Summary, "--testing-task", fmt.Sprint(r.TaskID), "--actor", "tdd")
	c.run("session-pause", "--reason", strings.Repeat("<", 1024))
	var status rpc.SessionStatus
	raw := c.run("session-status", "--json")
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	w := status.Workflow
	encoded, err := json.Marshal(w)
	if err != nil || len(encoded)+len(`,"workflow":`) > 8192 || w.Stage != "session-resume" || !strings.HasPrefix(w.Reason, "Run session-resume. ") || w.TestingTask == nil || w.TestingTask.TaskID != r.TaskID || w.TestingTask.Testing.Attempt.StepID != step || w.TestingTask.Work == nil || w.TestingTask.Work.RunningSince != "" {
		t.Fatal(len(encoded), err, w.Stage, w.Truncated)
	}
	for _, field := range []string{"testing_task.testing.source_revision", "testing_task.testing.source_digest"} {
		if !slices.Contains(w.Truncated, field) {
			t.Fatal(w.Truncated)
		}
	}
	var task rpc.TaskDetail
	if err := json.Unmarshal([]byte(c.run("task-show", fmt.Sprint(r.TaskID), "--json")), &task); err != nil || task.Testing.Source != (rpc.Source{Revision: source, Digest: source}) {
		t.Fatal(err)
	}
	if got := c.context("--view", "verify"); got.TestingTask.Testing.Source != task.Testing.Source || got.Task.Testing.Source != task.Testing.Source || got.TestingTask.Testing.Attempt.StepID != step {
		t.Fatal("Context source was changed")
	}
	if got := c.exportSession(); got.Next.TestingTask.Testing.Source != task.Testing.Source {
		t.Fatal("Export source was changed")
	}
}

func TestTestingRoundCorrectionRejectsStepLink(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.run("task-add", "--review-task", "--summary", "Review #1")
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.run("correction-add", reviewBatch(decision))
	report := correctionPass(decision, 2, "second")
	bad := strings.Replace(report, "{", `{"testing_step_id":9999,`, 1)
	if got, err := c.cmd("correction-check", bad, "--session-id", c.id).CombinedOutput(); err == nil || !strings.Contains(string(got), "invalid correction-check report") {
		t.Fatal(string(got), err)
	}
	c.run("correction-check", report)
}

func TestTestingRoundEarlyReviewHold(t *testing.T) {
	c, decision := testingSetup(t)
	r := c.registerTesting(decision)
	step := c.namedStart(r.Summary, "--testing-task", fmt.Sprint(r.TaskID), "--actor", "tdd")
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "B", "passed", step))
	}
	c.expectNext("step-finish", `"testing_task":`)
	request := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.expectNext("task-review", `"task_id":1`)
	finish := []string{"step-finish", fmt.Sprint(step), "--outcome", "succeeded"}
	c.reject("", finish...)
	if got := c.context("--view", "verify", "--task-id", fmt.Sprint(r.TaskID)); got.Action != "task-review" || got.Task.Status != "active" || got.Task.Testing.Attempt.StepID != step || got.Checks.Pending != 0 {
		t.Fatal(got)
	}
	c.run("task-review", "1", reviewReply(request, "B", "approved", "[]"))
	c.expectNext("step-finish", fmt.Sprintf(`"step_id":%d`, step))
	c.run(finish...)
	c.expectNext("review")
}

func TestTestingRoundSelectedReview(t *testing.T) {
	c, decision := testingSetup(t)
	r := c.registerTesting(decision)
	start := func() int64 {
		return c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
	}
	step := start()
	request := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	if got := c.context("--view", "review", "--task-id", "1"); got.Action != "task-review" || got.View.Review.Target != 1 || got.View.Review.RequestID != request {
		t.Fatal(got)
	}
	c.run("task-review", "1", reviewReply(request, "B", "approved", "[]"))
	check := func(action string) {
		t.Helper()
		base := c.context("--view", "review")
		selected := c.context("--view", "review", "--task-id", "1")
		review := selected.View.Review
		if selected.Action != action || selected.Actor != base.Actor || selected.Task.TaskID != 1 || base.Task.TaskID != r.TaskID ||
			review.DecisionID != decision || !reflect.DeepEqual(review, base.View.Review) || len(review.Findings) != 2 ||
			review.Findings[0].Number != 2 || review.Findings[1].Number != 1 || review.Findings[0].Outcome != "passed" || review.Findings[1].Outcome != "passed" {
			t.Errorf("%s: selected review %+v, default %+v", action, review, base.View.Review)
		}
		task := selected.TestingTask
		if task == nil || task.TaskID != r.TaskID || task.Testing.ReviewID != decision || task.Testing.Attempt.StepID != step || task.Testing.Attempt.Actor != "tdd" {
			t.Errorf("%s: testing task %+v", action, task)
		}
		text := c.run("session-context", "--view", "review", "--task-id", "1")
		label := fmt.Sprintf("[testing] %s · decision #%d · tdd · step %d", r.Summary, decision, step)
		first, second := strings.Index(text, "Finding #2 ·"), strings.Index(text, "Finding #1 ·")
		if !strings.Contains(text, "Task #1 ·") || !strings.Contains(text, label) || !strings.Contains(text, fmt.Sprintf("Decision #%d · changes_requested", decision)) || first < 0 || first >= second {
			t.Errorf("%s: selected text %s", action, text)
		}
	}
	check("verify")
	c.run("step-finish", fmt.Sprint(step), "--outcome", "failed")
	check("step-start")
	step = start()
	check("verify")
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", testingReport(name, "B", "passed", step))
	}
	check("step-finish")
	c.run("session-pause", "--reason", "Wait")
	check("session-resume")
	c.run("session-resume")
	blocker := c.reviewEvent("checkpoint-set", `{"reporter":"tdd","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"Wait"}`)
	check("blocked")
	c.saveSnapshot(blocker, "B")
	c.run("plan-draft")
	check("draft-decision")
	c.run("plan-discard", "--revision", "2")
	c.stream("plan-import", questionPlan)
	check("answer")
	req := c.answerRequest(c.answerOrigin(), "3", answerBody)
	req.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 3 1 pending "))))
	if status := postAnswers(req); status != 204 {
		t.Fatal(status)
	}
	check("revise")
	c.run("plan-discard", "--revision", "3")
	c.run("step-finish", fmt.Sprint(step), "--outcome", "succeeded")
	c.expectNext("review")
}

func TestTestingRoundNumberAcrossRevisions(t *testing.T) {
	c, decision := testingSetup(t)
	first := c.registerTesting(decision)
	c.namedStart(first.Summary, "--testing-task", fmt.Sprint(first.TaskID), "--actor", "tdd")
	c.run("plan-draft")
	c.run("plan-approve", "--revision", "2")
	c.expectNext("verify")
	revision2 := func(report string) string { return strings.Replace(report, `"revision":1`, `"revision":2`, 1) }
	for _, name := range []string{"Build", "Browser"} {
		c.run("session-verify", revision2(testingReport(name, "C", "passed", 0)))
	}
	decision = c.reviewEvent("session-review", revision2(bindSnapshot(changesReport, "C")))
	c.run("correction-add", revision2(reviewBatch(decision)))
	for _, fix := range []struct {
		number int
		name   string
	}{{2, "second"}, {1, "first"}} {
		c.run("correction-check", revision2(correctionPass(decision, fix.number, fix.name)))
	}
	var next rpc.EditResult
	raw := c.run("task-add", "--testing-task", "--review-id", fmt.Sprint(decision), "--json")
	if err := json.Unmarshal([]byte(raw), &next); err != nil || next.TaskID <= first.TaskID || next.Revision != 2 || next.Testing == nil || next.Testing.Round != 3 || next.Summary != "Final testing #3" {
		t.Fatal(raw, err)
	}
	var registrations []int64
	for _, event := range c.namedHistory().Events {
		if event.Kind == "testing-task-added" {
			registrations = append(registrations, event.Testing.Round)
		}
	}
	if !slices.Equal(registrations, []int64{2, 3}) {
		t.Fatal(registrations)
	}
}

func TestTestingRoundWorkflowHolds(t *testing.T) {
	for _, status := range []string{"open", "active"} {
		t.Run(status, func(t *testing.T) {
			c, decision := testingSetup(t)
			r := c.registerTesting(decision)
			start := []string{"step-start", r.Summary, "--testing-task", "5", "--actor", "tdd"}
			var step int64
			if status == "active" {
				step = c.namedStart(r.Summary, "--testing-task", "5", "--actor", "tdd")
				for _, name := range []string{"Build", "Browser"} {
					c.run("session-verify", testingReport(name, "B", "passed", step))
				}
			}
			check := func(action, actor string, held bool) {
				t.Helper()
				c.expectNext(action, `"actor":"`+actor+`"`, `"testing_task":`)
				var result rpc.SessionStatus
				if err := json.Unmarshal([]byte(c.run("session-status", "--json")), &result); err != nil || result.Workflow.Stage != action {
					t.Fatal(result, err)
				}
				context := c.context("--view", "verify")
				explicit := c.context("--view", "verify", "--task-id", "1")
				if context.Task == nil || context.Task.TaskID != 5 || explicit.Task == nil || explicit.Task.TaskID != 1 || context.Actor != actor || context.Action != action || explicit.Action != action {
					t.Fatal(context, explicit)
				}
				for _, task := range []*rpc.TaskSummary{result.Workflow.TestingTask, context.TestingTask, &context.Task.TaskSummary, explicit.TestingTask} {
					if task == nil || task.TaskID != 5 || task.Testing == nil || task.Status != status || task.Testing.ReviewID != decision {
						t.Fatal(task)
					}
					if status == "active" && (task.Work == nil || (task.Work.RunningSince == "") != held || task.Testing.Attempt == nil || task.Testing.Attempt.StepID != step) {
						t.Fatal(task)
					}
					if status == "open" && (task.Work != nil || task.Testing.Attempt != nil) {
						t.Fatal(task)
					}
				}
				if held {
					if status == "active" {
						c.reject("", "step-finish", fmt.Sprint(step), "--outcome", "succeeded")
					} else {
						c.reject("", start...)
					}
				}
			}
			c.run("session-pause", "--reason", "Wait")
			check("session-resume", "agent", true)
			c.run("session-resume")
			blocker := c.reviewEvent("checkpoint-set", `{"reporter":"tdd","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"Wait"}`)
			check("blocked", "agent", true)
			c.saveSnapshot(blocker, "B")
			c.stream("plan-import", questionPlan)
			check("answer", "owner", true)
			req := c.answerRequest(c.answerOrigin(), "2", answerBody)
			req.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 2 1 pending "))))
			if status := postAnswers(req); status != 204 {
				t.Fatal(status)
			}
			check("revise", "agent", true)
			c.run("plan-discard", "--revision", "2")
			if status == "active" {
				check("step-finish", "tdd", false)
				c.run("step-finish", fmt.Sprint(step), "--outcome", "succeeded")
			} else {
				check("step-start", "tdd", false)
			}
		})
	}
}
