package main_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A pending waiter must keep stdout open without sending even a partial result.
type planWaiter struct {
	cmd    *exec.Cmd
	stderr bytes.Buffer
	first  chan struct{}
	output chan string
}

func startPlanWait(c editorCLI, revision string, flags ...string) *planWaiter {
	c.t.Helper()
	waiter := &planWaiter{cmd: c.cmd(append([]string{"plan-wait", "--session-id", c.id, "--revision", revision, "--json"}, flags...)...), first: make(chan struct{}), output: make(chan string, 1)}
	waiter.cmd.Stderr = &waiter.stderr
	stdout, err := waiter.cmd.StdoutPipe()
	if err != nil {
		c.t.Fatal(err)
	}
	if err := waiter.cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	go func() {
		var prefix [1]byte
		n, _ := stdout.Read(prefix[:])
		close(waiter.first)
		rest, _ := io.ReadAll(stdout)
		waiter.output <- string(prefix[:n]) + string(rest)
	}()
	return waiter
}

func (w *planWaiter) expect(t *testing.T, want, reason string) {
	t.Helper()
	select {
	case out := <-w.output:
		err := w.cmd.Wait()
		if out != want || reason == "" && (err != nil || w.stderr.Len() != 0) || reason != "" && (err == nil || !strings.Contains(w.stderr.String(), reason)) {
			t.Fatalf("plan-wait: %q, %v, %q", out, err, w.stderr.String())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("plan-wait did not wake")
	}
}

// Observe the invocation via the read-only dashboard before changing the session.
func awaitWaiters(t *testing.T, sessionURL string, count int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		body := dashboardPage(t, sessionURL+"/activity?view=commands", 200)
		if strings.Count(body, "plan-wait</strong> · running") == count {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not observe %d waiters", count)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestPlanWaitDashboardApproval(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Initial\n## Task 1 First\n")
	run := func(args ...string) string { return strings.TrimSpace(output(t, c.cmd(args...))) }
	origin := strings.TrimSuffix(run("server-start"), "/rpc")
	page := origin + "/dashboard/session/" + c.id
	plan := page + "/plan"
	tag := approvalTag(t, plan, c.id, "1")
	wait := startPlanWait(c, "1")
	awaitWaiters(t, page, 1)
	other := run("session-start", "--project-id", "reader", "--issue", "Other plan", "--working-tree", "/missing", "--branch", "demo")
	run("plan-edit", "--goal", "Other", "--session-id", other)
	run("plan-approve", "--session-id", other, "--revision", "1")
	c.expectNext("approve")
	select {
	case <-wait.first:
		t.Fatal("stdout closed or received data while decision was outstanding")
	// Cross the real discovery deadline while approval is still pending.
	case <-time.After(10100 * time.Millisecond):
	}
	second := startPlanWait(c, "1")
	awaitWaiters(t, page, 2)
	approveDashboard(t, plan+"/approve?revision=1", origin, tag, 204)
	want := `{"session_id":"` + c.id + `","revision":1,"decision":"approved"}` + "\n"
	wait.expect(t, want, "")
	second.expect(t, want, "")
	c.expectNext("start")
	if got := c.run("session-history", "--commands", "--json"); strings.Count(got, `"command":"plan-wait"`) != 2 {
		t.Fatal(got)
	}
	run("server-stop")
	run("server-start")
	if got := c.run("plan-wait", "--revision", "1", "--json"); got != want {
		t.Fatal(got)
	}
	c.run("plan-draft")
	if got := c.run("plan-wait", "--revision", "1"); got != c.id+" 1 approved\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "2")
	c.reject("superseded", "plan-wait", "--revision", "1")
}

func TestPlanWaitInterruptedAndReplaced(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Plan\n## Task 1 First\n")
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	page := origin + "/dashboard/session/" + c.id
	c.reject("revision not found", "plan-wait", "--revision", "2")
	cancelled := startPlanWait(c, "1")
	awaitWaiters(t, page, 1)
	if err := cancelled.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if got := <-cancelled.output; got != "" || cancelled.cmd.Wait() == nil {
		t.Fatal("interruption indicated approval")
	}
	awaitWaiters(t, page, 0)
	waiting := startPlanWait(c, "1")
	awaitWaiters(t, page, 1)
	c.run("plan-edit", "--goal", "Changed")
	waiting.expect(t, "", "superseded")
	waiting = startPlanWait(c, "2")
	awaitWaiters(t, page, 1)
	c.run("plan-reject", "--revision", "2", "--reason", "Change this heading")
	waiting.expect(t, "", "Change this heading")
	c.reject("rejected", "plan-wait", "--revision", "2")
	c.run("plan-approve", "--revision", "2")
	c.run("plan-draft")
	waiting = startPlanWait(c, "3")
	awaitWaiters(t, page, 1)
	c.run("plan-discard", "--revision", "3")
	waiting.expect(t, "", "discarded")
	c.run("plan-draft")
	waiting = startPlanWait(c, "4")
	awaitWaiters(t, page, 1)
	target := page + "/delete"
	postDeletion(t, target, origin, deletionToken(t, dashboardPage(t, target, 200)), 303)
	waiting.expect(t, "", "session not found")
}

func TestPlanWaitShutdownRecovery(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Example\n## Task 1 First\n")
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	waiting := startPlanWait(c, "1")
	awaitWaiters(t, origin+"/dashboard/session/"+c.id, 1)
	output(t, c.cmd("server-stop"))
	if out := <-waiting.output; out != "" || waiting.cmd.Wait() == nil {
		t.Fatal("server shutdown indicated approval")
	}
	output(t, c.cmd("server-start"))
	c.expectNext("approve")
	waiting = startPlanWait(c, "1")
	// An approval racing subscription must be observed in either order.
	c.run("plan-approve", "--revision", "1")
	waiting.expect(t, `{"session_id":"`+c.id+`","revision":1,"decision":"approved"}`+"\n", "")
}
