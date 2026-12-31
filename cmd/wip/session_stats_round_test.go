package main_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionStatsUsageRound(t *testing.T) {
	c, decision := testingSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.saveSnapshot(0, "B")
	round := c.registerTesting(decision)
	start := func() int64 {
		return c.namedStart(round.Summary, "--testing-task", fmt.Sprint(round.TaskID), "--actor", "tdd")
	}
	first := start()
	build := strings.Replace(batchPass, "Ada", "tdd", 1)
	browser := strings.Replace(build, "Build", "Browser", 1)
	initial := testingBatch("first", first, build+","+strings.Replace(browser, "passed", "failed", 1))
	result := c.batch(initial)
	c.run("step-finish", fmt.Sprint(first), "--outcome", "failed")
	retry := start()
	passed := c.batch(testingBatch("retry", retry, browser))
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	c.expectNext("review")
	stats := func() rpc.SessionStats {
		t.Helper()
		var result rpc.SessionStats
		raw := c.run("session-stats", "--json")
		if err := json.Unmarshal([]byte(raw), &result); err != nil || result.ActiveUS == nil {
			t.Fatal(raw, err)
		}
		return result
	}
	before := stats()
	if before.Usage != nil || strings.Contains(c.run("session-stats", "--json"), `"usage":`) {
		t.Fatal("missing usage must be omitted")
	}
	snapshot := c.run("session-history", "--json") + c.run("session-next", "--json") + c.run("task-show", fmt.Sprint(round.TaskID), "--json")
	sample := strings.Replace(usageSample, `"task_id":6,"step_id":1`, fmt.Sprintf(`"task_id":%d,"step_id":%d`, round.TaskID, first), 1)
	c.run("usage-add", sample)
	c.reject("conflict", "usage-add", strings.Replace(sample, "386008", "386009", 1))
	c.reject("superseded", "usage-add", strings.NewReplacer("request-42", "stale", `"revision":1`, `"revision":2`).Replace(sample))
	c.reject("", "usage-add", strings.NewReplacer("request-42", "wrong-task", `"task_id":5`, `"task_id":1`).Replace(sample))
	second := fmt.Sprintf(`{"actor":"tdd","worker_id":"worker-b","sample_id":"second","revision":1,"step_id":%d,"stage":"full_verification","observed_at":"2026-01-02T10:01:00Z","input_tokens":1000,"cached_input_tokens":900,"output_tokens":10}`, retry)
	c.run("usage-add", second)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if got := c.run("usage-add", second, "--json"); !strings.Contains(got, `"replayed":true`) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(c.batch(initial), result) {
		t.Fatal("batch replay changed event IDs")
	}
	if after := c.run("session-history", "--json") + c.run("session-next", "--json") + c.run("task-show", fmt.Sprint(round.TaskID), "--json"); after != snapshot {
		t.Fatal("usage or replay changed workflow")
	}
	after := stats()
	if !reflect.DeepEqual(after.Usage, c.usageSummary()) || after.Usage == nil ||
		!reflect.DeepEqual(before.ActiveUS, after.ActiveUS) || before.Counts != after.Counts ||
		!reflect.DeepEqual(before.Stages, after.Stages) || !reflect.DeepEqual(before.Details, after.Details) {
		t.Fatal("statistics or usage changed after restart", after)
	}
	totals := after.Usage.Totals
	if totals.Requests != 2 || totals.Input != 387008 || totals.Output != 47 || *totals.Cached != 14084 || *totals.Uncached != 372924 ||
		len(after.Usage.Tasks.Rows) != 1 || after.Usage.Tasks.Rows[0].Name != fmt.Sprint(round.TaskID) {
		t.Fatal(after.Usage)
	}
	if !strings.Contains(c.run("session-stats"), c.run("usage-summary")) {
		t.Fatal("text summaries disagree")
	}
	details := map[int64]rpc.StatsDetail{}
	for _, detail := range after.Details {
		details[detail.EventID] = detail
	}
	failed := details[result.Items[1].EventID]
	recovered := details[passed.Items[0].EventID]
	if failed.TestingStepID != first || recovered.TestingStepID != retry || failed.RegistrationID == 0 ||
		recovered.RegistrationID != failed.RegistrationID || recovered.RetryOf != failed.EventID || recovered.Round != 2 ||
		recovered.ReviewID != decision || recovered.Stage != "full_verification" {
		t.Fatal(failed, recovered)
	}
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
	c.reject("closed", "usage-add", strings.Replace(second, "second", "late", 1))
	if !reflect.DeepEqual(stats().Usage, after.Usage) {
		t.Fatal("late usage altered totals")
	}
}

func TestSessionStatsBatchInterruption(t *testing.T) {
	race := strings.Replace(batchPass, "Build", "Race", 1)
	for _, tc := range []struct {
		name    string
		reports string
		trigger int
	}{
		{"later failure", batchPass + "," + strings.Replace(race, "passed", "failed", 1), 1},
		{"later invalidation", batchPass + "," + strings.Replace(race, "passed", "invalidated", 1), 1},
		{"first failure", strings.Replace(batchPass, "passed", "failed", 1) + "," + race, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Checks\n- Build\n- Race\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			c.saveSnapshot(0, "A")
			c.batch(batchDocument("before", batchPass+","+race))
			c.run("task-add", "--review-task", "--summary", "Review")
			step := c.startRound(2, "Review")
			raw := batchDocument("interrupt", tc.reports)
			result := c.batch(raw)
			if len(result.Items) != 2 {
				t.Fatal(result)
			}
			trigger := result.Items[tc.trigger].EventID
			history := c.namedHistory().Events
			var finish int64
			for i, event := range history {
				if event.Kind == "step-finished" && event.StepID != nil && *event.StepID == step {
					if finish != 0 || i == 0 || history[i-1].ID != trigger || history[i-1].InvocationID != event.InvocationID {
						t.Fatal("wrong interruption", event)
					}
					finish = event.ID
				}
			}
			if finish == 0 {
				t.Fatal("missing review interruption")
			}
			verify := func() {
				t.Helper()
				var stats rpc.SessionStats
				if err := json.Unmarshal([]byte(c.run("session-stats", "--json")), &stats); err != nil {
					t.Fatal(err)
				}
				for _, d := range stats.Details {
					if d.Kind == "step-started" && d.StepID == step {
						if d.SupersededBy != trigger || d.FinishEventID != finish || !d.ObservedEnd || d.Outcome != "interrupted" {
							t.Fatalf("got trigger %d, want %d, finish %d", d.SupersededBy, trigger, finish)
						}
						return
					}
				}
				t.Fatal("missing review attempt")
			}
			verify()
			if !reflect.DeepEqual(c.batch(raw), result) || !reflect.DeepEqual(c.namedHistory().Events, history) {
				t.Fatal("replay changed event identity")
			}
			verify()
		})
	}
}
