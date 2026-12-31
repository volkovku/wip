package main_test

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

// The scheduler belongs to the test host. Only its workers and recovery
// actions talk to the isolated CLI.
type idleNotice struct {
	session             string
	revision, task      int64
	owner, step, digest string
	phase               string
}

type idleCoordinator struct {
	mode                    string
	now, deadline, interval int
	active, last            idleNotice
	wakes                   []int
	requests                int
}

// A delivery wins a tie with an empty deadline.
func (c *idleCoordinator) advance(at int, poll func()) {
	for c.mode != "events" && c.deadline < at {
		c.now = c.deadline
		c.wakes = append(c.wakes, c.now)
		if c.mode == "fixed" {
			c.dispatch(poll)
		} else {
			c.interval = min(240, 2*c.interval)
		}
		c.deadline += c.interval
	}
	c.now = at
}

func (c *idleCoordinator) input(at int, poll, respond func()) {
	c.advance(at, poll)
	c.dispatch(respond)
}

func (c *idleCoordinator) deliver(at int, notice idleNotice, poll, publish, respond func()) {
	c.advance(at, poll)
	if publish != nil {
		publish()
	}
	expected := c.active
	expected.phase = notice.phase
	if notice == c.last || notice != expected {
		return
	}
	c.last = notice
	c.dispatch(respond)
	c.interval = 60
	c.deadline = at + c.interval
}

// Count simulated model calls at dispatch, independently of wakes and CLI reads.
func (c *idleCoordinator) dispatch(action func()) {
	c.requests++
	action()
}

func TestIdleCoordinator(t *testing.T) {
	cmd, _ := sessionServer(t)
	defer output(t, cmd("server-stop"))
	for _, mode := range []string{"fixed", "events", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			runIdleTrial(t, newIdleWorker(t, cmd), mode)
			if mode != "fixed" {
				t.Run("input", func(t *testing.T) {
					testIdleCoordinatorInput(t, newIdleWorker(t, cmd), mode)
				})
			}
		})
	}
}

func newIdleWorker(t *testing.T, cmd func(...string) *exec.Cmd) handoffWorker {
	t.Helper()
	root := t.TempDir()
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "reader",
		"--issue", "Quiet verification", "--branch", "demo", "--working-tree", root)))
	w := handoffWorker{editorCLI: editorCLI{t, cmd, id}, root: root}
	w.stream("plan-import", "# Verify\n## Checks\n- Pages\n- Layout\n## Task 1 Final testing #1\n## Task 2 Full review #1\n### Requires\n- 1\n")
	w.run("plan-approve", "--revision", "1")
	w.write(w.file(), "Reader\n")
	w.save("Start page 1") // The shared fixture uses this to initialize the checkpoint.
	return w
}

func runIdleTrial(t *testing.T, w handoffWorker, mode string) {
	t.Helper()
	first := w.claim(w.contract(1, "start"), "tdd")
	initial := w.active(1, "tdd", first, "verify")
	if initial.Checks.Pending != 2 || !slices.Equal(initial.View.Verify.Session, []rpc.ContextCheck{
		{Name: "Pages", Position: 1, Outcome: "missing"}, {Name: "Layout", Position: 2, Outcome: "missing"},
	}) {
		t.Fatal(initial)
	}
	original := idleNotice{w.id, 1, 1, "worker A", first, w.digest(), "progress"}
	c := idleCoordinator{mode: mode, active: original, deadline: 60, interval: 60}
	poll := func() {
		if !w.eligible(w.active(1, "tdd", c.active.step, "")) {
			t.Fatal("source changed")
		}
	}
	var before, after rpc.History
	w.read(&before, "session-history", "--commands")
	var progressAt, nextAt, blockedAt, completedAt, reviewAt int
	var pages int64
	c.deliver(300, original, poll, func() {
		progressAt = c.now
		w.read(&after, "session-history", "--commands")
		w.reviewEvent("session-verify", handoffReport("Pages", "passed", w.digest()))
	}, func() {
		nextAt = c.now
		got := w.active(1, "tdd", first, "verify")
		w.verifyChecks(got, "missing", 1)
		pages = got.View.Verify.Session[0].EventID
	})
	quietWakes, quietRequests := len(c.wakes), c.requests
	reads := 0
	for _, row := range after.Commands.Rows[len(before.Commands.Rows):] {
		if row.Command == "session-context" && row.Outcome == "succeeded" {
			reads++
		} else if !row.Retrospective {
			t.Fatal("unexpected quiet command", row)
		}
	}
	t.Logf("%s quiet: empty wakes=%d reads=%d simulated requests=%d delivery=%d next=%d", mode, quietWakes, reads, quietRequests, progressAt, nextAt)
	if progressAt != 300 || nextAt != 300 {
		t.Fatal("delayed handoff")
	}
	switch mode {
	case "fixed":
		if quietWakes != 4 || reads != 4 || quietRequests != 5 {
			t.Fatal("wrong fixed baseline")
		}
	case "events":
		if quietWakes != 0 || reads != 0 || quietRequests != 1 {
			t.Fatal("event path polled during silence")
		}
	case "fallback":
		if !slices.Equal(c.wakes, []int{60, 180}) || reads != 0 || quietRequests != 1 {
			t.Fatal("unbounded fallback or polling")
		}
	}

	// The worker stops before the coordinator releases its claim. A new
	// coordinator recovers the checkpoint and the outstanding check.
	unexpected := func() { t.Fatal("duplicate or stale delivery dispatched work") }
	c.deliver(305, original, poll, nil, unexpected)
	block := original
	block.phase = "blocked"
	c.deliver(315, block, poll, func() {
		active := w.active(1, "tdd", first, "")
		w.run("task-block", "1", "--actor", "tdd", "--if-version", fmt.Sprint(active.Task.Version), "--reason", "Worker stopped")
	}, func() {
		blockedAt = c.now
		got := idleBlocked(t, w, first)
		w.save("Resume Layout", fmt.Sprintf("Pages event %d, step %s", pages, first))
		got = idleBlocked(t, w, first)
		w.run("task-handoff", "1", `{"reporter":"tdd","done":["Pages"],"remaining":["Layout"],"decisions":[],"uncertainties":[]}`, "--if-version", fmt.Sprint(got.Task.Version))
		idleBlocked(t, w, first)
		w.run("step-finish", first, "--outcome", "interrupted")
		got = idleBlocked(t, w, "")
		w.run("task-unblock", "1", "--actor", "tdd", "--if-version", fmt.Sprint(got.Task.Version))
	})
	resume := w.contract(1, "resume")
	handoff := resume.View.Contract.Handoff
	cp := w.checkpoint()
	if cp.EventID != resume.Checkpoint.EventID || cp.Report.NextAction != "Resume Layout" || !slices.Contains(cp.Report.CheckRefs, fmt.Sprintf("Pages event %d, step %s", pages, first)) {
		t.Fatal(cp)
	}
	if handoff == nil || !slices.Equal(handoff.Done, []string{"Pages"}) || !slices.Equal(handoff.Remaining, []string{"Layout"}) {
		t.Fatal(handoff)
	}
	second := w.claim(resume, "tdd")
	got := w.active(1, "tdd", second, "verify")
	w.verifyChecks(got, "missing", 1)
	if second == first || got.View.Verify.Session[0].EventID != pages {
		t.Fatal("lost prior result or reused attempt")
	}
	current := idleNotice{w.id, 1, 1, "worker B", second, w.digest(), "complete"}
	c.active = current
	stale := original
	stale.phase = "complete"
	c.deliver(390, stale, poll, nil, unexpected)
	c.deliver(1015, current, poll, func() {
		completedAt = c.now
		w.reviewEvent("session-verify", handoffReport("Layout", "passed", w.digest()))
	}, func() {
		w.verifyChecks(w.active(1, "tdd", second, "verify"), "passed", 0)
		w.close(1, second, "tdd")
		reviewAt = c.now
		w.contract(2, "start")
	})
	c.deliver(1016, current, poll, nil, unexpected)
	if blockedAt != 315 || completedAt != 1015 || reviewAt != completedAt {
		t.Fatal("late transition", blockedAt, completedAt)
	}
	if mode == "fallback" && !slices.Equal(c.wakes, []int{60, 180, 375, 495, 735, 975}) {
		t.Fatal("fallback bounds or reset", c.wakes)
	}
	t.Logf("%s full trial: wakes=%v requests=%d blocked=%d completed=%d next=%d", mode, c.wakes, c.requests, blockedAt, completedAt, reviewAt)
	if mode == "fixed" && c.requests != 18 || mode != "fixed" && c.requests != 3 {
		t.Fatal("unexpected dispatch", c.requests)
	}
	checkIdleHistory(t, w, first, second, pages)
	var log rpc.History
	w.read(&log, "session-history", "--commands")
	t.Logf("context count=%d", log.Commands.Work.ByCommand["session-context"])
}

func idleBlocked(t *testing.T, w handoffWorker, step string) rpc.SessionContext {
	t.Helper()
	var got rpc.SessionContext
	w.read(&got, "session-context", "--task-id", "1")
	if got.SessionID != w.id || got.Revision == nil || *got.Revision != 1 || got.Approval == nil || *got.Approval != "approved" || got.Draft != nil ||
		got.Task == nil || got.Task.TaskID != 1 || got.Task.Status != "blocked" || got.Task.BlockReason == nil || *got.Task.BlockReason != "Worker stopped" ||
		!w.eligible(got) || got.Checks.Pending != 1 {
		t.Fatal(got)
	}
	claim := got.Task.Claim
	if step == "" && claim != nil || step != "" && (claim == nil || claim.Actor != "tdd" || fmt.Sprint(claim.StepID) != step) {
		t.Fatal(claim)
	}
	return got
}

func checkIdleHistory(t *testing.T, w handoffWorker, first, second string, pages int64) {
	t.Helper()
	var history rpc.History
	w.read(&history, "session-history")
	var events []string
	for _, e := range history.Events {
		kind := e.Kind
		switch kind {
		case "step-started", "step-finished":
			kind += fmt.Sprintf(" %d %s", *e.StepID, e.Outcome)
		case "session-verify":
			check := e.CheckReport
			if check == nil || check.Outcome != "passed" || *check.SourceRevision != handoffBase ||
				*check.SourceDigest != w.digest() || check.Name == "Pages" && e.ID != pages {
				t.Fatal(e)
			}
			kind += " " + check.Name
		}
		events = append(events, kind)
	}
	want := []string{"session-started", "plan-imported", "plan-approved", "checkpoint-set",
		"task-started", "step-started " + first + " ", "session-verify Pages",
		"task-blocked", "checkpoint-set", "task-handoff", "step-finished " + first + " interrupted",
		"task-unblocked", "task-started", "step-started " + second + " ", "session-verify Layout",
		"step-finished " + second + " succeeded", "task-completed"}
	if !slices.Equal(events, want) {
		t.Fatal("unexpected workflow", events)
	}
}

func testIdleCoordinatorInput(t *testing.T, w handoffWorker, mode string) {
	t.Helper()
	step := w.claim(w.contract(1, "start"), "tdd")
	initial := w.active(1, "tdd", step, "verify")
	notice := idleNotice{w.id, 1, 1, "worker A", step, w.digest(), "progress"}
	c := idleCoordinator{mode: mode, active: notice, deadline: 60, interval: 60}
	poll := func() { t.Fatal("input triggered polling") }
	var before, after rpc.History
	w.read(&before, "session-history", "--commands")
	var received int
	c.input(17, poll, func() { received = c.now })
	if received != 17 || len(c.wakes) != 0 || c.requests != 1 || c.active != notice {
		t.Fatal("missed user input or changed assignment", c)
	}
	w.read(&after, "session-history", "--commands")
	for _, row := range after.Commands.Rows[len(before.Commands.Rows):] {
		if row.Command != "session-history" || !row.Retrospective {
			t.Fatal("input triggered a CLI command", row)
		}
	}
	active := w.active(1, "tdd", step, "verify")
	if !w.eligible(active) || active.Task.Version != initial.Task.Version || active.Checks.Pending != 2 {
		t.Fatal("input changed workflow", active)
	}
	c.deliver(18, notice, poll, func() {
		w.reviewEvent("session-verify", handoffReport("Pages", "passed", w.digest()))
	}, func() {
		w.verifyChecks(w.active(1, "tdd", step, "verify"), "missing", 1)
	})
	if c.requests != 2 || len(c.wakes) != 0 {
		t.Fatal("missed subsequent worker progress", c)
	}
}

func TestIdleCoordinatorRepeatTesting(t *testing.T) {
	worker, decision := testingSetup(t)
	defer output(t, worker.cmd("server-stop"))
	worker.saveSnapshot(0, "B")
	round := worker.registerTesting(decision)
	start := func() int64 {
		return worker.namedStart(round.Summary, "--testing-task", fmt.Sprint(round.TaskID), "--actor", "tdd")
	}
	first := start()
	built := strings.Replace(batchPass, "Ada", "tdd", 1)
	browser := strings.Replace(built, "Build", "Browser", 1)
	failed := strings.Replace(browser, "passed", "failed", 1)
	batch := testingBatch("first", first, built+","+failed)
	old := idleNotice{worker.id, 1, round.TaskID, "worker A", fmt.Sprint(first), "B", "failed"}
	host := idleCoordinator{mode: "events", active: old}
	unexpected := func() { t.Fatal("duplicate or stale notice advanced the workflow") }
	host.deliver(10, old, unexpected, func() {
		worker.batch(batch)
		worker.run("step-finish", old.step, "--outcome", "failed")
	}, func() {
		got := worker.view("verify")
		if got.Action != "step-start" || got.Checks.Pending != 1 || got.Checks.First.Name != "Browser" || got.TestingTask.Testing.Attempt.StepID != first {
			t.Fatal(got)
		}
	})
	retry := start()
	current := idleNotice{worker.id, 1, round.TaskID, "worker B", fmt.Sprint(retry), "B", "complete"}
	host.active = current
	old.phase = "complete"
	host.deliver(20, old, unexpected, func() { worker.batch(batch) }, unexpected)
	stale := current
	stale.digest = "A"
	host.deliver(21, stale, unexpected, nil, unexpected)
	got := worker.view("verify")
	if got.Checks.Pending != 1 || got.TestingTask.Testing.Attempt.StepID != retry {
		t.Fatal(got)
	}
	host.deliver(22, current, unexpected, func() {
		worker.batch(testingBatch("retry", retry, browser))
		worker.run("step-finish", current.step, "--outcome", "succeeded")
	}, func() { worker.expectNext("review") })
	host.deliver(23, current, unexpected, nil, unexpected)
	if host.requests != 2 {
		t.Fatal(host.requests)
	}
	worker.run("task-add", "--review-task", "--summary", "Review #2")
	worker.reviewEvent("session-review", bindSnapshot(approvalReport, "B"), "--delivery", "/missing")
	apply := worker.namedStart("Apply changes", "--delivery-task", "7", "--actor", "lead")
	worker.run("step-finish", fmt.Sprint(apply), "--outcome", "succeeded")
	destination := func() string {
		return fmt.Sprint(worker.namedStart("Destination testing", "--delivery-task", "8", "--actor", "tdd"))
	}
	old = idleNotice{worker.id, 1, 8, "worker C", destination(), "B", "interrupted"}
	host.active = old
	host.deliver(30, old, unexpected, func() {
		worker.run("step-finish", old.step, "--outcome", "interrupted")
	}, func() { worker.expectNext("step-start", "Destination testing") })
	current = idleNotice{worker.id, 1, 8, "worker D", destination(), "B", "complete"}
	host.active = current
	old.phase = "complete"
	host.deliver(31, old, unexpected, nil, unexpected)
	worker.expectNext("step-finish", current.step)
	host.deliver(32, current, unexpected, func() {
		worker.run("step-finish", current.step, "--outcome", "succeeded")
	}, func() { worker.expectNext("session-finish") })
	host.deliver(33, current, unexpected, nil, unexpected)
	if host.requests != 4 {
		t.Fatal(host.requests)
	}
	worker.run("session-finish")
}
