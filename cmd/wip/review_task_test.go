package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) reviewTask(id int64, status string, review, finding int64) {
	c.t.Helper()
	raw := c.run("task-show", fmt.Sprint(id), "--json")
	var task rpc.TaskDetail
	if err := json.Unmarshal([]byte(raw), &task); err != nil || task.TaskID != id || !task.ReviewTask || task.Status != status || task.ReviewID != review || task.Finding != finding || task.Claim != nil {
		c.t.Fatal(raw, err)
	}
}

func TestReviewTaskFinalRound(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.run("task-add", "--summary", "Draft only")
	before := func() string {
		return c.run("plan-export", "--revision", "1") + c.run("plan-preview", "--revision", "1") + c.run("plan-export") + c.run("plan-preview") + c.run("task-show", "1", "--json")
	}
	plans := before()
	add := []string{"task-add", "--review-task", "--summary", "Review #1", "--details", "Check <resize>", "--json"}
	var edit rpc.EditResult
	raw := c.run(add...)
	if err := json.Unmarshal([]byte(raw), &edit); err != nil || edit.TaskID != 4 || !edit.ReviewTask || edit.Revision != 1 || edit.Approval != "approved" {
		t.Fatalf("expected a review task on approved revision 1, got %s (%v)", raw, err)
	}
	if plans != before() {
		t.Fatal("review task changed the active plan, draft or completed task")
	}
	c.expectNext("review", `"completed":2,"total":3`, `"review_task_id":4`)
	c.reviewTask(4, "open", 0, 0)
	if got := c.run("task-list"); got != "#1 closed First\n#2 closed Next\n#4 open [review] Review #1\n" {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"task-show", "4"}, {"session-export"}} {
		if got := c.run(args...); !strings.Contains(got, "[review] Review #1") {
			t.Fatal(got)
		}
	}
	history := c.run("session-history", "--json")
	c.reject("already", add...)
	c.reject("task not found", "task-start", "4")
	c.reject("task not found", "task-done", "4")
	c.reject("task not found", "criterion-add", "4", "Invented work")
	if got := c.run("session-history", "--json"); got != history {
		t.Fatal("refused operations wrote events")
	}
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	dashboardPage(t, url, 200, "[review] Review #1", "Check &lt;resize&gt;")
	if got := c.run("session-status"); !strings.Contains(got, "2/3") {
		t.Fatal(got)
	}
	decision := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.reviewTask(4, "closed", decision, 0)
	c.expectNext("draft-decision", `"completed":3,"total":3`)
	export := c.exportSession()
	if len(export.Tasks) != 3 || !export.Tasks[2].ReviewTask || export.Tasks[2].ReviewID != decision || strings.Contains(export.Plan.Markdown, "Review #1") {
		t.Fatal(export)
	}
	c.reject("correction", "task-add", "--review-task", "--summary", "Extra work", "--review-id", fmt.Sprint(decision), "--finding", "1")
	c.run("plan-discard", "--revision", "2")
	c.run("session-finish")
}

func (c editorCLI) reviewFixes(decision int64, first int) {
	c.t.Helper()
	fix := func(finding int, title string) []string {
		return []string{"task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(finding), "--summary", title}
	}
	resize := fix(2, "Restore focus after resize")
	empty := fix(1, "Handle an empty list")
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.reject("correction", fix(3, "Unrelated")...)
	c.reject("correction", empty...)
	if got := c.run(resize...); got != fmt.Sprintln(first) {
		c.t.Fatal(got)
	}
	c.reject("already", resize...)
	if got := c.run(empty...); got != fmt.Sprintln(first+1) {
		c.t.Fatal(got)
	}
	c.expectNext("correct", fmt.Sprintf(`"review_task_id":%d`, first))
	c.reviewEvent("correction-check", strings.Replace(correctionPass(decision, 2, "second"), "passed", "failed", 1))
	c.reviewTask(int64(first), "open", decision, 2)
	if got := c.run("task-show", fmt.Sprint(first)); !strings.Contains(got, "failed") || !strings.Contains(got, "go test ./second") {
		c.t.Fatal(got)
	}
	c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.reviewTask(int64(first), "closed", decision, 2)
	c.expectNext("correct", fmt.Sprintf(`"review_task_id":%d`, first+1))
	before := c.run("task-list", "--json")
	output(c.t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(c.t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	dashboardPage(c.t, url, 200, "[review] Restore focus after resize", "[review] Handle an empty list", fmt.Sprintf("Decision #%d", decision), "Finding #2")
	if got := c.run("task-list", "--json"); got != before {
		c.t.Fatal(got)
	}
	c.reviewEvent("correction-check", correctionPass(decision, 1, "first"))
	c.reviewTask(int64(first+1), "closed", decision, 1)
}

func TestReviewTaskFinalCorrections(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Review #1")
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.reviewTask(3, "closed", decision, 0)
	c.reviewFixes(decision, 4)
	c.expectNext("verify")
	c.reject("checks", "session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.reject("Review", "session-finish")
	c.reject("source", "session-review", bindSnapshot(approvalReport, "A"))
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
	export := c.exportSession()
	if export.Next.Total != 6 || export.Next.Completed != 6 || len(export.Tasks) != 6 {
		t.Fatal(export.Next)
	}
	for i, want := range []string{"Review #1", "Restore focus after resize", "Handle an empty list", "Review #2"} {
		task := export.Tasks[i+2]
		if task.TaskID != int64(i+3) || task.Status != "closed" || !task.ReviewTask || task.Summary != want {
			t.Fatal(task)
		}
	}
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"review-task-added"`) != 4 || strings.Count(got, `"kind":"correction-check"`) != 3 {
		t.Fatal(got)
	}
}

func TestReviewTaskEarlyCorrections(t *testing.T) {
	c := reviewSetup(t)
	add := []string{"task-add", "--review-task", "--summary", "Review #1"}
	c.reject("No review", add...)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run(add...)
	c.expectNext("task-review", `"task_id":1`, `"review_task_id":3`)
	c.reject("review", "task-start", "2")
	c.reject("review", "task-done", "2")
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
	c.reviewTask(3, "closed", decision, 0)
	c.reviewFixes(decision, 4)
	c.reject("review", "task-done", "2")
	request = c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.expectNext("task-review", `"task_id":1`, `"review_task_id":6`)
	c.reviewEvent("task-review", "1", reviewReply(request, "B", "approved", "[]"))
	c.expectNext("start", `"task_id":2`, `"completed":5,"total":6`)
	export := c.exportSession()
	for i, id := range []int64{1, 3, 4, 5, 6, 2} {
		task := export.Tasks[i]
		if task.TaskID != id || task.ReviewTask && task.ReviewTarget != 1 {
			t.Fatal(export.Tasks)
		}
	}
	c.run("task-done", "2")
	c.expectNext("verify")
	c.run("session-verify", strings.NewReplacer("./ui", "./...", `"A"`, `"B"`).Replace(earlyPass))
	c.run("task-add", "--review-task", "--summary", "Review #3")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
}

func TestReviewTaskSuperseded(t *testing.T) {
	c := reviewSetup(t)
	old := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Review #1")
	c.run("task-reopen", "1", "--reason", "Repeat checks")
	c.reject("closed", "task-review", "1", reviewReply(old, "A", "approved", "[]"))
	c.reviewTask(3, "closed", 0, 0)
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"review_superseded":true`) {
		t.Fatal(got)
	}
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	c.run("task-done", "2")
	c.expectNext("verify", `"completed":3,"total":3`)
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
	if export := c.exportSession(); export.Next.Completed != 4 || !export.Tasks[1].ReviewSuperseded {
		t.Fatal(export.Tasks)
	}
}

// A first review registration has no event ID in the task-add response.
// Resolve it from the public trace before comparing it with the decision.
func (c editorCLI) assertApprovalTrace(approval, cause int64, delivery bool) int64 {
	c.t.Helper()
	var stats rpc.SessionStats
	if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
		c.t.Fatal(err)
	}
	if cause == -1 {
		for _, d := range stats.Details {
			if d.Kind == "review-task-added" {
				cause = d.EventID
				break
			}
		}
	}
	var decision, transfer bool
	for _, d := range stats.Details {
		if d.EventID == approval {
			decision = true
		} else if d.Kind == "step-started" && d.Stage == "transfer" && d.ReviewID == approval {
			transfer = true
			if d.ElapsedUS == nil || *d.ElapsedUS <= 0 {
				c.t.Fatal(d)
			}
		} else {
			continue
		}
		if d.SupersededBy != cause {
			c.t.Errorf("event %d %s superseded by %d, want %d", d.EventID, d.Kind, d.SupersededBy, cause)
		}
	}
	if !decision || transfer != delivery || cause < 0 {
		c.t.Fatal(stats.Details)
	}
	return cause
}

func TestReviewTaskRequiresCleanSourceDecision(t *testing.T) {
	withFindings := strings.Replace(approvalReport, "[]", `["Outstanding defect"]`, 1)
	for _, prior := range []struct{ name, report string }{
		{"unbound", approvalReport},
		{"with findings", bindSnapshot(withFindings, "B")},
		{"unbound with findings", withFindings},
	} {
		t.Run(prior.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 1 Offline")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			original := c.reviewEvent("session-review", prior.report)
			c.expectNext("session-finish") // Legacy behavior until the first marked round.
			request := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
			c.run("task-add", "--review-task", "--summary", "Review #1")
			marker := c.assertApprovalTrace(original, -1, false)
			c.reviewEvent("task-review", "1", reviewReply(request, "B", "approved", "[]"))
			c.expectNext("review")
			c.reject("Review", "session-finish")
			export := c.exportSession()
			if len(export.Evidence) == 0 || export.Evidence[0].EventID != original || export.Evidence[0].Current {
				t.Fatal(export.Evidence)
			}
			c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
			c.assertApprovalTrace(original, marker, false)
			c.run("session-finish")
		})
	}
	c := newEditor(t, "# Goal\n## Task 1 Offline")
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-add", "--review-task", "--summary", "Review #1")
	c.reject("source", "session-review", approvalReport)
	c.reject("findings", "session-review", bindSnapshot(strings.Replace(approvalReport, "[]", `["Remaining error"]`, 1), "A"))
	c.expectNext("review", `"review_task_id":2`)
	c.reject("Review", "session-finish")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
}

func TestReviewTaskEarlyFixSupersedesFinalEvidence(t *testing.T) {
	for _, tc := range []struct {
		name                                                  string
		marked, checks, failed, changed, lateMarker, delivery bool
		testingOnly                                           bool
	}{
		{name: "testing only", testingOnly: true, checks: true},
		{name: "marked", marked: true, checks: true},
		{name: "no suite", marked: true},
		{name: "legacy", checks: true},
		{name: "failed first", marked: true, failed: true},
		{name: "source change", changed: true},
		{name: "marker after correction", lateMarker: true},
		{name: "delivery", delivery: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := earlyPlan
			if !tc.checks {
				plan = strings.Replace(plan, "## Checks\n- go test ./...\n", "", 1)
			}
			c := newEditor(t, plan)
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-check", "1", earlyPass)
			c.run("task-done", "1")
			c.run("task-done", "2")
			suite := strings.NewReplacer("./ui", "./...", `"A"`, `"B"`).Replace(earlyPass)
			approval := bindSnapshot(approvalReport, "B")
			var pass int64
			if tc.testingOnly {
				// Repeat testing is the first marker. Use legacy final review
				// and corrections so no review registration can mask it.
				c.run("session-verify", testingReport("go test ./...", "A", "passed", 0))
				final := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
				c.reviewEvent("correction-add", reviewBatch(final))
				c.reviewEvent("correction-check", correctionPass(final, 2, "second"))
				c.reviewEvent("correction-check", correctionPass(final, 1, "first"))
				round := c.registerTesting(final)
				if history := c.run("session-history", "--json"); strings.Count(history, `"kind":"testing-task-added"`) != 1 || strings.Contains(history, `"kind":"review-task-added"`) || strings.Contains(history, `"kind":"delivery-task-added"`) {
					t.Fatal(history)
				}
				step := c.namedStart(round.Summary, "--testing-task", fmt.Sprint(round.TaskID), "--actor", "tdd")
				pass = c.reviewEvent("session-verify", testingReport("go test ./...", "B", "passed", step))
				c.run("step-finish", fmt.Sprint(step), "--outcome", "succeeded")
			} else if tc.checks {
				pass = c.reviewEvent("session-verify", suite)
			}
			var original int64
			if tc.delivery {
				original = c.reviewEvent("session-review", approval, "--delivery", "/missing")
				step := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "3", "--actor", "lead"))
				c.run("step-finish", step, "--outcome", "succeeded")
			} else {
				original = c.reviewEvent("session-review", approval)
				c.expectNext("session-finish")
			}

			risk := strings.Replace(earlyRequest, `"A"`, `"B"`, 1)
			request := c.reviewEvent("task-review", "1", risk)
			if tc.marked {
				c.run("task-add", "--review-task", "--summary", "Review #1")
			}
			decision := c.reviewEvent("task-review", "1", reviewReply(request, "B", "changes_requested", `["First","Second"]`))
			c.reviewEvent("correction-add", reviewBatch(decision))
			var cause int64
			source := "B"
			if tc.changed {
				source = "C"
			}
			for _, fix := range []struct {
				finding int
				name    string
			}{{2, "second"}, {1, "first"}} {
				if tc.marked {
					c.run("task-add", "--review-task", "--summary", fix.name, "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(fix.finding))
				}
				check := strings.Replace(correctionPass(decision, fix.finding, fix.name), `"B"`, `"`+source+`"`, 1)
				if tc.failed && fix.finding == 2 {
					cause = c.reviewEvent("correction-check", strings.Replace(check, "passed", "failed", 1))
					c.assertApprovalTrace(original, cause, tc.delivery)
				}
				event := c.reviewEvent("correction-check", check)
				if cause == 0 && (tc.marked || tc.changed || tc.delivery || tc.testingOnly) {
					cause = event
				}
				c.assertApprovalTrace(original, cause, tc.delivery)
				if tc.checks && fix.finding == 2 {
					c.run("session-verify", suite)
				}
			}
			request = c.reviewEvent("task-review", "1", strings.Replace(risk, `"B"`, `"`+source+`"`, 1))
			if tc.marked || tc.lateMarker {
				c.run("task-add", "--review-task", "--summary", "Review #2")
			}
			if tc.lateMarker {
				cause = c.assertApprovalTrace(original, -1, false)
			}
			c.reviewEvent("task-review", "1", reviewReply(request, source, "approved", "[]"))
			if cause == 0 {
				c.assertApprovalTrace(original, 0, false)
				c.expectNext("session-finish")
				c.run("session-finish")
				return
			}
			if tc.checks {
				c.expectNext("verify")
				c.reject("checks", "session-review", approval)
				c.reject("checks", "session-finish")
				c.run("session-verify", suite)
			}
			c.expectNext("review")
			c.reject("Review", "session-finish")
			current := func(event int64) bool {
				t.Helper()
				for _, evidence := range c.exportSession().Evidence {
					if evidence.EventID == event {
						return evidence.Current
					}
				}
				t.Fatalf("missing export evidence for event %d", event)
				return false
			}
			if current(original) || pass != 0 && current(pass) {
				t.Fatal("superseded evidence is still current")
			}
			approval = bindSnapshot(approvalReport, source)
			if tc.delivery {
				c.reviewEvent("session-review", approval, "--delivery", "/missing")
				c.expectNext("step-start", "Apply changes")
			} else {
				reapproval := c.reviewEvent("session-review", approval)
				c.expectNext("session-finish")
				if current(original) || !current(reapproval) {
					t.Fatal("export must retain only the new approval as current")
				}
				c.run("session-finish")
			}
			c.assertApprovalTrace(original, cause, tc.delivery)
		})
	}
}

func TestReviewTaskRequiresBoundChecks(t *testing.T) {
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	for _, tc := range []struct{ name, fields string }{
		{"missing pair", ""},
		{"missing digest", `,"source_revision":"base"`},
		{"missing revision", `,"source_digest":"A"`},
		{"blank digest", `,"source_revision":"base","source_digest":"\t"`},
		{"blank revision", `,"source_revision":"\u00a0","source_digest":"A"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := reviewSetup(t)
			c.run("task-done", "2")
			partial := strings.Replace(suite, `,"source_revision":"base","source_digest":"A"`, tc.fields, 1)
			pass := c.reviewEvent("session-verify", partial)
			c.expectNext("review")
			c.run("task-add", "--review-task", "--summary", "Review #1")
			c.expectNext("verify", `"review_task_id":3`)
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			c.reject("", "session-review", approvalReport)
			c.reject("checks", "session-finish")
			export := c.exportSession()
			if export.Next.Action != "verify" || export.CurrentSource != nil || len(export.Evidence) != 2 || export.Evidence[1].EventID != pass || export.Evidence[1].Current {
				t.Fatal(export)
			}
			c.run("session-verify", suite)
			c.expectNext("review", `"review_task_id":3`)
			c.reject("source", "session-review", bindSnapshot(approvalReport, "B"))
			c.reject("Review", "session-finish")
			c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
			c.run("session-finish")
		})
	}
}

func TestReviewTaskReturnedSource(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	first := c.saveSnapshot(0, "A")
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Review #1")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.expectNext("session-finish")
	second := c.saveSnapshot(first, "B")
	c.run("session-verify", suite) // Late A must not pass for B or a subsequent A.
	c.saveSnapshot(second, "A")
	c.expectNext("verify")
	c.reject("checks", "session-finish")
	c.run("session-verify", suite)
	c.expectNext("review")
	c.reject("Review", "session-finish")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
}

func TestReviewTaskIncompleteCheckAfterApproval(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.saveSnapshot(0, "A")
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Review #1")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	late := strings.Replace(suite, `"source_revision":"base","source_digest":"A"`, `"source_digest":"B"`, 1)
	c.run("session-verify", late)
	c.expectNext("session-finish")
	for _, digest := range []string{"", "\t"} {
		c.run("session-verify", strings.Replace(suite, `"A"`, fmt.Sprintf("%q", digest), 1))
		c.expectNext("verify")
		c.reject("checks", "session-finish")
		c.run("session-verify", suite)
		c.expectNext("session-finish")
	}
	c.run("session-finish")
}
