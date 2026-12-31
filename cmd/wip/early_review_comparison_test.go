package main_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// The outer session tracks the work. Each generated document gets its own
// fresh import, so a retained prerequisite cannot mask a producer defect.
type reviewTrial struct {
	editorCLI
	fixture              editorCLI
	digest               string
	checkpoint           int64
	evidence             []string
	started              time.Time
	first                *time.Duration
	reviews              []time.Duration
	planned, corrections []time.Duration
}

func (r *reviewTrial) save(ref string) {
	r.t.Helper()
	r.evidence = append(r.evidence, ref)
	report := rpc.CheckpointReport{
		Reporter: "tdd", Revision: 1, IfEventID: r.checkpoint, BaseCommit: "base",
		InitialSnapshot: "/missing/start", VerifiedSnapshot: "/missing/" + r.digest, VerifiedDigest: r.digest,
		Environment: map[string]string{}, NextAction: "Review generated output", CheckRefs: r.evidence,
	}
	data, err := json.Marshal(report)
	if err != nil {
		r.t.Fatal(err)
	}
	r.checkpoint = r.reviewEvent("checkpoint-set", string(data))
}

func (r *reviewTrial) generate(document string) {
	r.t.Helper()
	id := strings.TrimSpace(output(r.t, r.cmd("session-start", "--project-id", "generated", "--issue", "Inspect output", "--branch", "demo", "--working-tree", "/missing")))
	r.fixture = editorCLI{r.t, r.cmd, id}
	r.fixture.stream("plan-import", document)
	r.digest = fmt.Sprintf("%x", sha256.Sum256([]byte(document)))
}

func (r *reviewTrial) check(name string, started time.Time) string {
	return fmt.Sprintf(`{"reporter":"tdd","revision":1,"name":%q,"outcome":"passed","started_at":%q,"finished_at":%q,"source_revision":"base","source_digest":%q}`,
		name, started.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), r.digest)
}

func (r *reviewTrial) requestReview() int64 {
	r.t.Helper()
	return r.reviewEvent("task-review", "1", fmt.Sprintf(`{"reporter":"lead","revision":1,"source_revision":"base","source_digest":%q,"risk":"Does task 3 still require 9?"}`, r.digest))
}

// The fixture suite checks valid markup and the unaffected task. The separate
// review probe checks the semantic requirement that the producer can lose.
func (r *reviewTrial) suite(planned bool) string {
	r.t.Helper()
	started := time.Now()
	validation := r.fixture.run("plan-validate", "--json")
	if !strings.Contains(validation, `"status":"ready"`) || len(r.fixture.prerequisites("9")) != 0 {
		r.t.Fatal(validation)
	}
	if planned {
		r.planned = append(r.planned, time.Since(started))
	} else {
		r.corrections = append(r.corrections, time.Since(started))
	}
	return r.check("Fixture suite", started)
}

func (r *reviewTrial) batch(early bool) {
	r.t.Helper()
	name := "Final testing #2"
	if early {
		name = "Early batch #1"
	}
	step := r.namedStart(name)
	got := r.view("verify")
	want := rpc.ContextNamedStep{StepID: step, Name: name, State: "open"}
	if !slices.Equal(got.View.Verify.NamedSteps.Open, []rpc.ContextNamedStep{want}) {
		r.t.Fatal(got)
	}
	report := r.suite(false)
	if !early {
		r.reviewEvent("session-verify", report)
	}
	r.run("step-finish", fmt.Sprint(step), "--outcome", "succeeded")
	got = r.view("verify")
	want.State, want.Outcome = "finished", "succeeded"
	if len(got.View.Verify.NamedSteps.Open) != 0 || !slices.Contains(got.View.Verify.NamedSteps.Recent, want) {
		r.t.Fatal(got)
	}
	r.save(fmt.Sprintf("%s step %d: %s", name, step, report))
}

// An independent round ends at its decision. The ordinary early claim can
// remain held across repairs and testing, which are outside these intervals.
func (r *reviewTrial) review(early, repeat bool) int64 {
	r.t.Helper()
	var request int64
	started := time.Now()
	if !repeat {
		id := "5"
		if early {
			id = "2"
		}
		r.run("task-start", id, "--actor", "review")
	}
	if early {
		request = r.requestReview()
	}
	if repeat {
		name := "Full review #2"
		if early {
			name = "Early review #2"
		}
		id := strings.TrimSpace(r.run("task-add", "--review-task", "--summary", name))
		r.namedStart(name, "--review-task", id, "--actor", "review")
	}
	got := r.view("review")
	if got.Source == nil || got.Source.Digest != r.digest || early && (got.View.Review.RequestID != request || got.View.Review.Target != 1 || got.Checks.Pending != 1) ||
		!early && got.Checks.Pending != 0 {
		r.t.Fatal(got)
	}
	if early && len(r.planned) != 0 || !early && len(r.planned) != 1 || repeat && len(r.corrections) != 1 {
		r.t.Fatal("review ran out of order")
	}
	decision, findings := "approved", "[]"
	if !hasRequiredEdge(r.fixture.prerequisites("3")) {
		decision, findings = "changes_requested", `["Task 3 lost prerequisite 9"]`
	}
	var event int64
	if early {
		event = r.reviewEvent("task-review", "1", reviewReply(request, r.digest, decision, findings))
	} else {
		if !repeat {
			r.run("task-done", "5", "--actor", "review")
		}
		reply := bindSnapshot(fmt.Sprintf(`{"reporter":"Lin","revision":1,"decision":%q,"findings":%s}`, decision, findings), r.digest)
		if decision == "approved" {
			event = r.reviewEvent("session-review", reply, "--delivery", "/missing")
		} else {
			event = r.reviewEvent("session-review", reply)
		}
	}
	finished := time.Now()
	r.reviews = append(r.reviews, finished.Sub(started))
	if decision == "approved" {
		return 0
	}
	if r.first != nil {
		r.t.Fatal("repair failed to restore the prerequisite")
	}
	first := finished.Sub(r.started)
	r.first = &first
	return event
}

func (r *reviewTrial) repair(decision int64) {
	r.t.Helper()
	const name = "Restore prerequisite"
	r.reviewEvent("correction-add", fmt.Sprintf(`{"reporter":"lead","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"producer","trigger":"new plan","check":"Required edge"}]}`, decision))
	id := strings.TrimSpace(r.run("task-add", "--review-task", "--summary", name, "--review-id", fmt.Sprint(decision), "--finding", "1"))
	r.namedStart(name, "--review-task", id, "--actor", "tdd")
	r.generate(repaired)
	started := time.Now()
	if !hasRequiredEdge(r.fixture.prerequisites("3")) {
		r.t.Fatal("required edge still missing")
	}
	r.recordFix(decision, 1, r.check("Required edge", started))
	r.save("Required edge restored")
}

func (r *reviewTrial) recordFix(decision int64, finding int, report string) int64 {
	r.t.Helper()
	event := r.reviewEvent("correction-check", fmt.Sprintf(`{"review_id":%d,"finding":%d,%s`, decision, finding, report[1:]))
	r.evidence = append(r.evidence, fmt.Sprintf("Decision %d finding %d event %d: %s", decision, finding, event, report))
	return event
}

func (r *reviewTrial) start(document string) int64 {
	r.t.Helper()
	r.run("plan-approve", "--revision", "1")
	r.started = time.Now()
	r.run("task-start", "1", "--actor", "tdd")
	r.generate(document)
	started := time.Now()
	if !strings.Contains(r.fixture.run("plan-validate", "--json"), `"status":"ready"`) {
		r.t.Fatal("invalid generated plan")
	}
	pass := r.reviewEvent("task-check", "1", r.check("Valid markup", started))
	r.save(fmt.Sprintf("Valid markup event %d", pass))
	r.run("task-done", "1", "--actor", "tdd")
	return pass
}

func (r *reviewTrial) runTrial(document string, early bool) {
	r.t.Helper()
	r.start(document)
	if early {
		if decision := r.review(true, false); decision != 0 {
			r.repair(decision)
			r.batch(true)
			r.review(true, true)
		}
		r.run("task-done", "2", "--actor", "review")
	}
	r.run("task-start", "3", "--actor", "tdd")
	if !strings.Contains(r.fixture.run("plan-export"), "## Task 3 Use") {
		r.t.Fatal("consumer cannot use the generated plan")
	}
	r.run("task-done", "3", "--actor", "tdd")
	r.run("task-start", "4", "--actor", "tdd")
	planned := r.reviewEvent("session-verify", r.suite(true))
	if early && planned <= r.checkpoint {
		r.t.Fatal("planned verification did not follow the batch checkpoint")
	}
	r.run("task-done", "4", "--actor", "tdd")
	if decision := r.review(false, false); decision != 0 {
		r.repair(decision)
		r.batch(false)
		r.review(false, true)
	}
	clean := time.Since(r.started)
	got := r.view("delivery")
	if got.Action != "step-start" || got.View.Delivery == nil || got.View.Delivery.Apply.Status != "open" ||
		got.Source == nil || got.Source.Digest != r.digest || r.digest != fmt.Sprintf("%x", sha256.Sum256([]byte(repaired))) {
		r.t.Fatal(got)
	}
	history := r.namedHistory()
	var suites, requests int
	var foundPlanned bool
	for _, event := range history.Events {
		if event.Kind == "session-verify" {
			suites++
			if event.ID == planned && event.CheckReport != nil && event.CheckReport.Name == "Fixture suite" {
				foundPlanned = true
			}
		}
		if event.TaskReview != nil && event.TaskReview.Risk != "" {
			requests++
		}
	}
	if !foundPlanned || early && (requests != 2 || suites != 1) || !early && (requests != 0 || suites != 1+len(r.corrections)) {
		r.t.Fatal("unexpected review requests or suite reports", requests, suites)
	}
	first := "missing"
	if r.first != nil {
		first = fmt.Sprint(r.first.Microseconds())
	}
	var reviewTime time.Duration
	for _, duration := range r.reviews {
		reviewTime += duration
	}
	r.t.Logf("first_us=%s clean_us=%d review_us=%d rounds=%v planned=%v corrections=%v", first, clean.Microseconds(), reviewTime.Microseconds(), r.reviews, r.planned, r.corrections)
}

func TestEarlyReviewComparison(t *testing.T) {
	const producer = `# Generate plans
## Checks
- Fixture suite
## Task 1 Generate prerequisites
### Checks
- Valid markup
`
	const consumer = `## Task 3 Consume plans
### Requires
- 1
## Task 4 Final testing #1
### Requires
- 3
## Task 5 Full review #1
### Requires
- 4`
	const gate = `## Task 2 Early review #1
### Requires
- 1
`
	for _, tc := range []struct {
		name, document  string
		early           bool
		rounds, batches int
	}{
		{"early", dropped, true, 3, 1},
		{"final", dropped, false, 2, 1},
		{"low-risk", repaired, false, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := producer + consumer
			if tc.early {
				plan = producer + gate + strings.Replace(consumer, "- 1", "- 2", 1)
			}
			r := reviewTrial{editorCLI: newEditor(t, plan)}
			defer output(t, r.cmd("server-stop"))
			r.runTrial(tc.document, tc.early)
			if len(r.planned) != 1 || len(r.corrections) != tc.batches || len(r.reviews) != tc.rounds || (r.first != nil) != (tc.batches == 1) {
				t.Fatal("unexpected suite or review count")
			}
		})
	}
}
