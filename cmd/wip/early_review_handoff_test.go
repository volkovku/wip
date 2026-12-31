package main_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const dropped = "# Goal\n## Task 9 Prepare\n## Task 3 Use"
const repaired = dropped + "\n### Requires\n- 9"

func (c editorCLI) prerequisites(id string) []rpc.Prerequisite {
	c.t.Helper()
	raw := c.run("dependency-list", id, "--json")
	var list rpc.PlanList
	if err := json.Unmarshal([]byte(raw), &list); err != nil || fmt.Sprint(list.TaskID) != id || list.Revision != 1 || list.Prerequisites == nil {
		c.t.Fatal(raw, err)
	}
	return *list.Prerequisites
}

func hasRequiredEdge(got []rpc.Prerequisite) bool {
	return slices.Equal(got, []rpc.Prerequisite{{TaskID: 9, Status: "open"}})
}

// Each output starts a new plan. Reimporting a retained task can preserve an old edge.
func TestEarlyReviewPrerequisite(t *testing.T) {
	for _, tc := range []struct {
		name, plan string
		matches    bool
	}{
		{"dropped", dropped, false},
		{"repaired", repaired, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "")
			defer output(t, c.cmd("server-stop"))
			c.stream("plan-import", tc.plan)
			got := c.prerequisites("3")
			if hasRequiredEdge(got) != tc.matches || !tc.matches && len(got) != 0 {
				t.Fatalf("prerequisites: %v, expected [{9 open}], match should be %t", got, tc.matches)
			}
			t.Logf("task 3 prerequisites: %v, expected [{9 open}], match: %t", got, tc.matches)
		})
	}
}

func reviewHandoff(t *testing.T, findings string) (*reviewTrial, rpc.Claim, int64, int64) {
	t.Helper()
	const plan = `# Generate plans
## Checks
- Fixture suite
## Task 1 Generate prerequisites
### Checks
- Valid markup
## Task 2 Early review #1
### Requires
- 1
## Task 3 Consume generated plans
### Requires
- 2`
	c := &reviewTrial{editorCLI: newEditor(t, plan)}
	pass := c.start(dropped)
	ready := c.view("verify", "--task-id", "1")
	if ready.Action != "start" || ready.TaskID == nil || *ready.TaskID != 2 || ready.Task.Status != "closed" || ready.Task.Claim != nil ||
		ready.Checkpoint.EventID != c.checkpoint || ready.Checks.Pending != 1 || len(ready.View.Verify.Task) != 1 ||
		ready.View.Verify.Task[0].Outcome != "passed" || ready.View.Verify.Task[0].EventID != pass {
		t.Fatal(ready)
	}

	raw := c.run("task-start", "2", "--actor", "review", "--json")
	var step rpc.StepStartResult
	if err := json.Unmarshal([]byte(raw), &step); err != nil || step.StepID <= 0 || step.StartedAt == "" {
		t.Fatal(raw, err)
	}
	claim := rpc.Claim{Actor: "review", StepID: step.StepID}
	active := c.context("--task-id", "2")
	if active.Task.Claim == nil || *active.Task.Claim != claim || active.Task.Status != "active" {
		t.Fatal(active)
	}
	request := c.requestReview()
	checkGate := func(event int64, action string) *rpc.ContextReview {
		t.Helper()
		got := c.view("review", "--task-id", "2")
		r := got.View.Review
		source := rpc.Source{Revision: "base", Digest: c.digest}
		if got.Action != action || got.Task.TaskID != 2 || got.Task.Claim == nil || *got.Task.Claim != claim ||
			got.Task.ReviewTask || got.ReviewTaskID != 0 || got.Checks.Pending != 1 ||
			r == nil || r.Target != 1 || r.RequestID != request || r.Round != nil || r.Revision != 1 ||
			r.Source == nil || *r.Source != source || !r.Current {
			t.Fatal(got, r)
		}
		hint := fmt.Sprintf("review #%d for task #1", event)
		c.reject(hint, "task-start", "3")
		c.reject(hint, "task-done", "3")
		return r
	}
	checkGate(request, "task-review")
	if hasRequiredEdge(c.fixture.prerequisites("3")) {
		t.Fatal("expected a missing prerequisite")
	}
	decision := c.reviewEvent("task-review", "1", reviewReply(request, c.digest, "changes_requested", findings))
	r := checkGate(decision, "correct")
	if r.DecisionID != decision || r.Decision != "changes_requested" || len(r.Findings) == 0 || r.Findings[0].Number != 1 {
		t.Fatal(r)
	}
	return c, claim, request, decision
}

func TestEarlyReviewHandoff(t *testing.T) {
	c, claim, request, decision := reviewHandoff(t, `["Task 3 lost prerequisite 9","The example omits its prerequisite"]`)
	before := c.digest
	c.reviewEvent("correction-add", fmt.Sprintf(`{"reporter":"lead","revision":1,"review_id":%d,"corrections":[{"finding":2,"location":"example","trigger":"new plan","check":"Example edge"},{"finding":1,"location":"producer","trigger":"new plan","check":"Required edge"}]}`, decision))
	for _, finding := range []int{2, 1} {
		c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(finding), "--summary", fmt.Sprintf("Fix %d", finding))
	}
	start := func(id, finding int) int64 {
		t.Helper()
		return c.namedStart(fmt.Sprintf("Fix %d", finding), "--review-task", fmt.Sprint(id), "--actor", "tdd")
	}
	held := func(id, finding int, step int64, outcome string) {
		t.Helper()
		got := c.view("review", "--task-id", "2")
		r := got.View.Review
		if got.Action != "correct" || got.ReviewTaskID != int64(id) || got.Task.Claim == nil || *got.Task.Claim != claim ||
			got.Approval == nil || *got.Approval != "approved" || got.Draft != nil || r.RequestID != request || r.DecisionID != decision ||
			len(r.Findings) != 2 || r.Findings[0].Number != 2 || r.Findings[1].Number != 1 {
			t.Fatal(got, r)
		}
		f := r.Findings[2-finding]
		if f.Marker == nil || f.Marker.TaskID != int64(id) || f.Marker.Attempt == nil ||
			f.Marker.Attempt.StepID != step || f.Marker.Attempt.Actor != "tdd" || f.Marker.Attempt.Outcome != outcome {
			t.Fatal(f)
		}
		c.reject(fmt.Sprintf("review #%d for task #1", decision), "task-start", "3")
	}
	first := start(4, 2)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	held(4, 2, first, "")
	c.reject("review", "step-start", "Fix 2", "--review-task", "4", "--actor", "tdd")
	c.reject("correction", "correction-check", fmt.Sprintf(`{"review_id":%d,"finding":1,%s`, decision, c.check("Required edge", time.Now())[1:]))
	started := time.Now()
	if strings.Contains(c.fixture.run("plan-export"), "### Requires") {
		t.Fatal("expected the example check to fail")
	}
	failed := c.recordFix(decision, 2, strings.Replace(c.check("Example edge", started), "passed", "failed", 1))
	held(4, 2, first, "failed")
	retry := start(4, 2)
	if retry == first {
		t.Fatal("retry reused the failed step")
	}
	held(4, 2, retry, "")
	c.generate(repaired)
	started = time.Now()
	if !strings.Contains(c.fixture.run("plan-export"), "### Requires\n- 9") {
		t.Fatal("example still omits the prerequisite")
	}
	c.recordFix(decision, 2, c.check("Example edge", started))
	held(5, 1, start(5, 1), "")
	started = time.Now()
	if !hasRequiredEdge(c.fixture.prerequisites("3")) {
		t.Fatal("missing prerequisite after repair")
	}
	c.recordFix(decision, 1, c.check("Required edge", started))
	c.save("Both focused checks passed")
	c.batch(true)
	c.expectNext("task-review", `"actor":"agent"`)
	c.reject(fmt.Sprintf("review #%d for task #1", decision), "task-done", "3")
	c.reject("stale", "task-review", "1", reviewReply(request, before, "approved", "[]"))
	next := c.requestReview()
	c.run("task-add", "--review-task", "--summary", "Early review #2")
	step := c.namedStart("Early review #2", "--review-task", "6", "--actor", "review")
	c.reject("stale", "task-review", "1", reviewReply(request, c.digest, "approved", "[]"))
	c.reject("stale", "task-review", "1", reviewReply(next, before, "approved", "[]"))
	got := c.view("review", "--task-id", "2")
	r := got.View.Review
	if got.Task.Claim == nil || *got.Task.Claim != claim || got.ReviewTaskID != 6 || r.RequestID != next ||
		r.Round == nil || r.Round.Attempt == nil || r.Round.Attempt.StepID != step || r.Round.Attempt.Actor != "review" {
		t.Fatal(got, r)
	}
	c.reject(fmt.Sprintf("review #%d for task #1", next), "task-start", "3")
	if !hasRequiredEdge(c.fixture.prerequisites("3")) {
		t.Fatal("repeat review found a missing edge")
	}
	c.reviewEvent("task-review", "1", reviewReply(next, c.digest, "approved", "[]"))
	c.expectNext("continue", `"task_id":2`)
	c.run("task-done", "2", "--actor", "review")
	c.expectNext("start", `"task_id":3`)
	c.run("task-start", "3", "--actor", "tdd")
	history := c.namedHistory()
	for _, e := range history.Events {
		if e.ID == failed && e.CorrectionCheck != nil && e.CorrectionCheck.Outcome == "failed" && e.CorrectionCheck.ReviewID == decision && e.CorrectionCheck.Finding == 2 {
			return
		}
	}
	t.Fatal("missing failed correction in history")
}

func TestEarlyReviewAmbiguousScope(t *testing.T) {
	c, claim, _, _ := reviewHandoff(t, `["Should the producer include optional dependencies?"]`)
	c.run("session-pause", "--reason", "Should the producer include optional dependencies?")
	c.run("plan-edit", "--description", "Distinguish required and optional dependencies.")
	c.run("task-add", "--summary", "Opt into optional dependencies", "--requires", "1")
	if raw := c.run("plan-validate", "--json"); !strings.Contains(raw, `"status":"ready"`) {
		t.Fatal(raw)
	}
	c.reject("blocked", "task-start", "3")
	c.reject("blocked", "task-done", "3")
	got := c.context("--task-id", "2")
	if got.State != "paused" || got.Draft == nil || got.Revision == nil || *got.Revision != 1 || got.Task.Claim == nil || *got.Task.Claim != claim {
		t.Fatal(got)
	}
	// Probe server rejection in this isolated fixture. The coordinator stays
	// paused until the user approves the replacement revision.
	c.run("session-resume")
	c.reject("", "task-start", "3")
	c.reject("", "task-done", "3")
	c.reject("", "session-review", bindSnapshot(approvalReport, c.digest), "--delivery", "/missing")
}
