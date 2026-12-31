package main_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func testingBatch(key string, step int64, items string) string {
	doc := strings.Replace(batchDocument(key, items), `"source_digest":"A"`, `"source_digest":"B"`, 1)
	if step == 0 {
		return doc
	}
	return strings.Replace(doc, "{", fmt.Sprintf(`{"testing_step_id":%d,`, step), 1)
}

func TestTestingRoundBatch(t *testing.T) {
	c, decision := testingSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.saveSnapshot(0, "B")
	round := c.registerTesting(decision)
	start := func() int64 {
		return c.namedStart(round.Summary, "--testing-task", fmt.Sprint(round.TaskID), "--actor", "tdd")
	}
	step := start()
	build := strings.Replace(batchPass, "Ada", "tdd", 1)
	browser := strings.Replace(build, "Build", "Browser", 1)
	failed := strings.Replace(browser, "passed", "failed", 1)
	batch := testingBatch("first", step, build+","+failed)
	reject := func(raw string) {
		t.Helper()
		before := c.namedHistory().Events
		failure(t, c.batchCommand(raw), "")
		if !reflect.DeepEqual(before, c.namedHistory().Events) {
			t.Fatal("rejected batch changed history")
		}
	}
	reject(testingBatch("unlinked", 0, build))
	reject(testingBatch("wrong", step+1, build))
	reject(strings.Replace(batch, `"source_digest":"B"`, `"source_digest":"A"`, 1))
	reject(strings.Replace(batch, `"revision":1`, `"revision":2`, 1))
	beforeOwner := c.namedHistory().Events
	mixed := strings.Replace(batch, failed, strings.Replace(failed, "tdd", "Ada", 1), 1)
	out, err := c.batchCommand(mixed).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "item 2") || !strings.Contains(string(out), "reporter") ||
		!strings.Contains(string(out), "tdd") || strings.Contains(string(out), "Ada") ||
		strings.Contains(string(out), "Browser") || strings.Contains(string(out), "/missing/log") ||
		!reflect.DeepEqual(beforeOwner, c.namedHistory().Events) {
		t.Fatal(string(out), err)
	}
	c.run("session-pause", "--reason", "Wait")
	reject(batch)
	c.run("session-resume")
	first := c.batch(batch)
	events := c.namedHistory().Events
	for i, item := range first.Items {
		event := events[len(events)-2+i]
		if event.ID != item.EventID || event.CheckReport == nil || event.CheckReport.TestingStepID != step ||
			item.StepID == nil || *item.StepID == step || !reflect.DeepEqual(item.StepID, event.StepID) {
			t.Fatal(event, item)
		}
	}
	if got := c.view("verify"); got.Checks.Pending != 1 || got.Checks.First.Name != "Browser" || got.Checks.First.Outcome != "failed" {
		t.Fatal(got)
	}
	c.reject("", "step-finish", fmt.Sprint(step), "--outcome", "succeeded")
	c.run("step-finish", fmt.Sprint(step), "--outcome", "failed")
	retry := start()
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	before := c.namedHistory().Events
	if got := c.batch(batch); !reflect.DeepEqual(got, first) || !reflect.DeepEqual(before, c.namedHistory().Events) {
		t.Fatal("replay changed events or steps", got)
	}
	failure(t, c.batchCommand(testingBatch("first", retry, build+","+failed)), "conflict")
	reject(testingBatch("stale", step, browser))
	c.reject("", "session-verify", testingReport("Browser", "B", "passed", step))
	c.batch(testingBatch("retry", retry, browser))
	c.expectNext("step-finish")
	invalid := strings.Replace(build, "passed", "invalidated", 1)
	if got := c.batch(testingBatch("invalidate", retry, invalid)); got.Items[0].StepID != nil {
		t.Fatal(got)
	}
	c.reject("", "step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	c.run("session-verify", testingReport("Build", "B", "passed", retry))
	c.reject("", "session-review", bindSnapshot(approvalReport, "B"))
	c.run("step-finish", fmt.Sprint(retry), "--outcome", "succeeded")
	c.expectNext("review")
	c.run("task-add", "--review-task", "--summary", "Review #2")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
}

func TestTestingRoundBatchCheckpointPatch(t *testing.T) {
	c, decision := testingSetup(t)
	defer output(t, c.cmd("server-stop"))
	cp := c.saveSnapshot(0, "B")
	r := c.registerTesting(decision)
	step := c.namedStart(r.Summary, "--testing-task", fmt.Sprint(r.TaskID), "--actor", "tdd")
	doc := testingBatch("build", step, strings.Replace(batchPass, "Ada", "tdd", 1))
	first := c.batch(doc)
	c.patch(cp, `"verified_snapshot":"/missing/C","verified_digest":"C"`, true)
	c.reject("", "step-finish", fmt.Sprint(step), "--outcome", "succeeded")
	history := c.namedHistory().Events
	if got := c.batch(doc); !reflect.DeepEqual(got, first) || !reflect.DeepEqual(history, c.namedHistory().Events) {
		t.Fatal("replay after supersession changed history", got)
	}
	failure(t, c.batchCommand(testingBatch("late", step, strings.Replace(batchPass, "Ada", "tdd", 1))), "")
	if got := c.exportSession().Tasks[4].Testing; got == nil || !got.Superseded || got.Attempt == nil || got.Attempt.Outcome != "interrupted" {
		t.Fatal(got)
	}
}

func TestTestingRoundBatchScope(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Build\n## Task 1 One\n### Checks\n- Build")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.saveSnapshot(0, "B")
	version := fmt.Sprint(c.view("task").Task.Version)
	doc := testingBatch("scope", 1, batchPass)
	before := c.namedHistory().Events
	failure(t, c.batchCommand(doc, "--task-id", "1", "--if-version", version), "testing_step_id")
	c.reject("testing_step_id", "task-check", "1", testingReport("Build", "B", "passed", 1), "--if-version", version)
	rows := c.namedHistory("--commands").Commands.Rows
	for _, command := range []string{"check-batch", "task-check"} {
		count := 0
		for _, row := range rows {
			if row.Command == command {
				if row.Origin != "client" || row.Outcome != "rejected" || row.TaskID == nil || *row.TaskID != 1 || row.ResponseBytes != nil {
					t.Fatal(row)
				}
				count++
			}
		}
		if count != 1 {
			t.Fatalf("%s recorded %d rejections", command, count)
		}
	}
	for _, value := range []string{"0", "-1", "null", `"1"`, "1.5", "9223372036854775808", `1,"testing_step_id":1`} {
		failure(t, c.batchCommand(strings.Replace(doc, `"testing_step_id":1`, `"testing_step_id":`+value, 1)), "")
	}
	failure(t, c.batchCommand(testingBatch("nested", 0, strings.Replace(batchPass, "{", `{"testing_step_id":1,`, 1))), "")
	failure(t, c.batchCommand(strings.Replace(doc, "testing_step_id", "unknown", 1)), "")
	failure(t, c.batchCommand(doc), "")
	if !reflect.DeepEqual(before, c.namedHistory().Events) || fmt.Sprint(c.view("task").Task.Version) != version {
		t.Fatal("invalid batch wrote evidence")
	}
	c.batch(testingBatch("scope", 0, batchPass), "--task-id", "1", "--if-version", version)
}
