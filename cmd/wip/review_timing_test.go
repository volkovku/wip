package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) timedMarker(id int64, status, actor, outcome string, step int64) {
	c.t.Helper()
	raw := c.run("task-show", fmt.Sprint(id), "--json")
	var task rpc.TaskDetail
	if err := json.Unmarshal([]byte(raw), &task); err != nil || task.Status != status || task.Claim != nil || task.ReviewAttempt == nil {
		c.t.Fatal(raw, err)
	}
	a := task.ReviewAttempt
	if a.StepID != step || a.Actor != actor || a.Outcome != outcome || a.StartedAt == "" || (a.FinishedAt == "") != (status == "active") {
		c.t.Fatal(raw)
	}
	if status == "active" {
		raw = c.run("session-next", "--json")
		var next rpc.SessionNext
		if err := json.Unmarshal([]byte(raw), &next); err != nil || next.ReviewTaskID != id || next.ReviewAttempt == nil || *next.ReviewAttempt != *a {
			c.t.Fatal(raw, err)
		}
		c.expectNext(next.Action, fmt.Sprintf(`"review_task_id":%d`, id))
		if raw = c.run("session-context", "--json"); !strings.Contains(raw, `"claim":null`) || !strings.Contains(raw, `"claims":[]`) {
			c.t.Fatal(raw)
		}
	}
}

func TestReviewTimingCorrection(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.reviewEvent("correction-add", reviewBatch(decision))
	for _, fix := range []struct{ number, name string }{{"2", "Fix focus"}, {"1", "Fix list"}} {
		c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", fix.number, "--summary", fix.name)
	}
	start := []string{"step-start", "Fix focus", "--review-task", "3", "--actor", "tdd", "--json"}
	c.reviewTask(3, "open", decision, 2)
	before := c.run("session-history", "--json")
	for _, args := range [][]string{
		{"--review-task", "3"}, {"--review-task", "0", "--actor", "tdd"}, {"--review-task", "3", "--actor", "review"},
		{"--review-task", "3", "--actor", "worker"}, {"--review-task", "3", "--actor", "tdd", "--task-id", "1"},
		{"--review-task", "3", "--actor", "tdd", "--delivery-task", "3"}, {"--review-task", "1", "--actor", "tdd"},
		{"--review-task", "4", "--actor", "tdd"},
	} {
		if _, err := c.cmd(append([]string{"step-start", "Fix focus", "--session-id", c.id}, args...)...).Output(); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if c.run("session-history", "--json") != before {
		t.Fatal("Rejected starts changed progress")
	}
	var previous int64
	attempt := func() int64 {
		raw := c.run(start...)
		var step rpc.StepStartResult
		if err := json.Unmarshal([]byte(raw), &step); err != nil || step.TaskID == nil || *step.TaskID != 3 || step.StepID <= previous {
			t.Fatal(raw, err)
		}
		previous = step.StepID
		c.timedMarker(3, "active", "tdd", "", previous)
		return previous
	}
	first := attempt()
	c.reject("review", start...)
	c.reject("review", "step-finish", fmt.Sprint(first), "--outcome", "succeeded")
	c.reject("correction", "correction-check", correctionPass(decision, 1, "first"))
	c.timedMarker(3, "active", "tdd", "", first)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.timedMarker(3, "active", "tdd", "", first)
	c.reviewEvent("correction-check", strings.Replace(correctionPass(decision, 2, "second"), "passed", "failed", 1))
	c.timedMarker(3, "open", "tdd", "failed", first)
	for _, outcome := range []string{"cancelled", "interrupted"} {
		step := attempt()
		c.run("step-finish", fmt.Sprint(step), "--outcome", outcome)
		c.timedMarker(3, "open", "tdd", outcome, step)
	}
	step := attempt()
	c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.timedMarker(3, "closed", "tdd", "succeeded", step)
	c.reject("review", start...)
	c.expectNext("correct", `"review_task_id":4`)
	history := c.run("session-history", "3", "--json")
	if strings.Count(history, `"kind":"step-started"`) != 4 || strings.Count(history, `"kind":"step-finished"`) != 4 || strings.Contains(history, "task-started") {
		t.Fatal(history)
	}
}

func (c editorCLI) startRound(id int64, name string) int64 {
	c.t.Helper()
	raw := c.run("step-start", name, "--review-task", fmt.Sprint(id), "--actor", "review", "--json")
	var result rpc.StepStartResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.TaskID == nil || *result.TaskID != id {
		c.t.Fatal(raw, err)
	}
	c.timedMarker(id, "active", "review", "", result.StepID)
	return result.StepID
}

func TestReviewTimingRounds(t *testing.T) {
	c := reviewSetup(t)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Early review")
	c.reject("review", "step-start", "Early review", "--review-task", "3", "--actor", "tdd")
	step := c.startRound(3, "Early review")
	c.reject("stale", "task-review", "1", reviewReply(request, "B", "approved", "[]"))
	c.timedMarker(3, "active", "review", "", step)
	c.run("session-pause", "--reason", "Wait")
	c.reject("paused", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.run("session-resume")
	c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
	c.timedMarker(3, "closed", "review", "succeeded", step)
	c.reject("correction", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.expectNext("correct")
}

func TestReviewTimingRepeat(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Full review")
	c.run("plan-draft")
	c.reject("review", "step-start", "Full review", "--review-task", "3", "--actor", "review")
	c.run("plan-discard", "--revision", "2")
	step := c.startRound(3, "Full review")
	c.reject("source", "session-review", bindSnapshot(approvalReport, "B"))
	c.timedMarker(3, "active", "review", "", step)
	c.run("session-verify", `{"reporter":"Lin","revision":1,"name":"go test ./...","outcome":"invalidated","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"}`)
	c.timedMarker(3, "open", "review", "interrupted", step)
	c.reject("review", "step-start", "Full review", "--review-task", "3", "--actor", "review")
	c.run("session-verify", suite)
	step = c.startRound(3, "Full review")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"))
	c.timedMarker(3, "closed", "review", "succeeded", step)
	c.run("session-finish")
	if got := c.run("session-history", "3", "--json"); strings.Count(got, `"kind":"step-finished"`) != 2 {
		t.Fatal(got)
	}
}

func TestReviewTimingSuperseded(t *testing.T) {
	c := reviewSetup(t)
	old := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Early review")
	step := c.startRound(3, "Early review")
	c.run("task-reopen", "1", "--reason", "Repeat checks")
	c.timedMarker(3, "closed", "review", "interrupted", step)
	c.reject("closed", "task-review", "1", reviewReply(old, "A", "approved", "[]"))
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.run("task-add", "--review-task", "--summary", "Final review")
	step = c.startRound(4, "Final review")
	c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.timedMarker(4, "closed", "review", "succeeded", step)
	c.expectNext("correct")
}

func TestReviewTimingCLI(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.run("task-add", "--review-task", "--summary", "Review #1")
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.run("task-add", "--review-task", "--summary", "Fix focus", "--review-id", fmt.Sprint(decision), "--finding", "2")
	c.reviewEvent("correction-check", strings.Replace(correctionPass(decision, 2, "second"), "10:00:01", "10:00:12", 1))
	for _, args := range [][]string{{"task-show", "4"}, {"task-list"}, {"session-status"}, {"session-context"}, {"session-export"}} {
		raw := c.run(args...)
		if !strings.Contains(raw, "12s") {
			t.Fatalf("%v: %s", args, raw)
		}
		raw = c.run(append(args, "--json")...)
		if !strings.Contains(raw, `"work":{"elapsed_us":12000000}`) {
			t.Fatalf("%v: %s", args, raw)
		}
	}
	if raw := c.run("task-show", "3", "--json"); strings.Contains(raw, `"work":`) {
		t.Fatal(raw)
	}
	if raw := c.run("task-show", "1", "--json"); !strings.Contains(raw, `"work":{"elapsed_us":1000000}`) {
		t.Fatal(raw)
	}
}

// Compare every existing task field independently of the changing clock.
func taskWithoutWork(t *testing.T, raw string) (string, rpc.WorkTime) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	var work rpc.WorkTime
	if err := json.Unmarshal(fields["work"], &work); err != nil {
		t.Fatal(raw, err)
	}
	delete(fields, "work")
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), work
}

func TestReviewTimingSourceReplacement(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Full review")
	step := c.startRound(3, "Full review")
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.timedMarker(3, "open", "review", "interrupted", step)
	c.reject("source", "session-review", bindSnapshot(approvalReport, "A"))
	c.reject("review", "session-review", bindSnapshot(approvalReport, "B"))
	c.expectNext("review", `"review_task_id":3`)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.reject("review", "session-review", bindSnapshot(approvalReport, "B"))
	step = c.startRound(3, "Full review")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.timedMarker(3, "closed", "review", "succeeded", step)
	if raw := c.run("session-history", "3", "--json"); strings.Count(raw, `"kind":"step-finished"`) != 2 {
		t.Fatal(raw)
	}
}

func TestReviewTimingHeldSupersession(t *testing.T) {
	c := reviewSetup(t)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Early")
	step := c.startRound(3, "Early")
	const checkpoint = `{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},%s}`
	blocker := c.reviewEvent("checkpoint-set", fmt.Sprintf(checkpoint, 0, `"blocker":"Wait"`))
	c.expectNext("blocked")
	c.reviewTask(3, "active", 0, 0)
	c.run("task-reopen", "1", "--reason", "Repeat checks")
	c.timedMarker(3, "closed", "review", "interrupted", step)
	c.reject("closed", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.run("checkpoint-set", fmt.Sprintf(checkpoint, blocker, `"next_action":"Continue"`))
	c.timedMarker(3, "closed", "review", "interrupted", step)
	raw := c.run("session-history", "3", "--json")
	if strings.Count(raw, `"kind":"step-finished"`) != 1 || !strings.Contains(raw, `"finish_observed":true`) {
		t.Fatal(raw)
	}
	c.expectNext("start", `"task_id":1`)
}

func TestReviewTimingDeliveryViews(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "destination")
	c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead")
	expect := func(running bool) rpc.WorkTime {
		t.Helper()
		var show rpc.TaskDetail
		var list rpc.TaskList
		var next rpc.SessionNext
		var status rpc.SessionStatus
		var ctx rpc.SessionContext
		decode := func(v any, args ...string) {
			t.Helper()
			raw := c.run(append(args, "--json")...)
			if err := json.Unmarshal([]byte(raw), v); err != nil {
				t.Fatal(raw, err)
			}
		}
		decode(&show, "task-show", "2")
		decode(&list, "task-list")
		decode(&next, "session-next")
		decode(&status, "session-status")
		decode(&ctx, "session-context")
		export := c.exportSession()
		if show.Work == nil || (show.Work.RunningSince != "") != running || ctx.Task == nil || ctx.Task.TaskID != 2 {
			t.Fatal(show, ctx)
		}
		for _, item := range []*rpc.TaskSummary{&list.Tasks[1], next.DeliveryTask, status.Workflow.DeliveryTask, ctx.DeliveryTask, &ctx.Task.TaskSummary, export.Next.DeliveryTask, &export.Tasks[1].TaskSummary} {
			if item == nil || item.TaskID != 2 || item.Work == nil || *item.Work != *show.Work {
				t.Fatalf("expected work %+v, got %+v", show.Work, item)
			}
		}
		return *show.Work
	}
	first := expect(true)
	c.run("session-pause", "--reason", "Wait")
	held := expect(false)
	if held.ElapsedUS < first.ElapsedUS {
		t.Fatal(first, held)
	}
	c.run("session-resume")
	resumed := expect(true)
	if resumed.ElapsedUS != held.ElapsedUS || resumed.RunningSince == first.RunningSince {
		t.Fatal(resumed)
	}
}

func TestReviewTimingFirstCheckpoint(t *testing.T) {
	for _, caseName := range []string{"matching", "changed", "replacement"} {
		t.Run(caseName, func(t *testing.T) {
			c := reviewSetup(t)
			defer output(t, c.cmd("server-stop"))
			request := c.reviewEvent("task-review", "1", earlyRequest)
			c.run("task-add", "--review-task", "--summary", "Early")
			step := c.startRound(3, "Early")
			const checkpoint = `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/verified","verified_digest":"%s","check_refs":[],"environment":{},"next_action":"Review"}`
			digest := "A"
			if caseName == "changed" {
				digest = "B"
			}
			c.run("checkpoint-set", fmt.Sprintf(checkpoint, digest))
			if caseName == "matching" {
				c.timedMarker(3, "active", "review", "", step)
				c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", "[]"))
				c.timedMarker(3, "closed", "review", "succeeded", step)
				return
			}
			if caseName == "replacement" {
				c.timedMarker(3, "active", "review", "", step)
				replacement := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, "resize", "focus", 1))
				c.timedMarker(3, "open", "review", "interrupted", step)
				c.reject("stale", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
				second := c.startRound(3, "Early")
				c.reviewEvent("task-review", "1", reviewReply(replacement, "A", "approved", "[]"))
				var stats rpc.SessionStats
				if raw := c.run("session-stats", "--json"); json.Unmarshal([]byte(raw), &stats) != nil {
					t.Fatal(raw)
				}
				attempts := map[int64]rpc.StatsDetail{}
				for _, d := range stats.Details {
					if d.Kind == "step-started" && d.TaskID == 3 {
						attempts[d.StepID] = d
					}
				}
				if len(attempts) != 2 || attempts[step].ReviewID != request || attempts[step].SupersededBy != replacement || attempts[step].Outcome != "interrupted" || attempts[second].ReviewID != replacement || attempts[second].Outcome != "succeeded" {
					t.Fatal(attempts)
				}
				return
			}
			c.timedMarker(3, "open", "review", "interrupted", step)
			c.reject("stale", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
			if raw := c.run("session-history", "3", "--json"); strings.Count(raw, `"kind":"step-finished"`) != 1 {
				t.Fatal(raw)
			}
		})
	}
}
