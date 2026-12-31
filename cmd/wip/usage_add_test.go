package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

const usageSample = `{"actor":"tdd","worker_id":"worker-a","sample_id":"request-42","revision":1,"task_id":6,"step_id":1,"observed_at":"2026-01-02T10:00:00Z","input_tokens":386008,"cached_input_tokens":13184,"output_tokens":37}`

func TestUsageCLI(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 6 Work")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("step-start", "work", "--task-id", "6")
	c.run("session-pause", "--reason", "Pause")
	before := c.run("session-history", "--json")
	add := func(raw string) string {
		cmd := c.cmd("usage-add", "--session-id", c.id, "-", "--json")
		cmd.Stdin = strings.NewReader(raw)
		return output(t, cmd)
	}
	exact := usageSample + strings.Repeat(" ", 4096-len(usageSample))
	if got := add(exact); !strings.Contains(got, `"replayed":false`) {
		t.Fatal(got)
	}
	if got := c.run("usage-add", usageSample, "--json"); !strings.Contains(got, `"replayed":true`) {
		t.Fatal(got)
	}
	for _, raw := range []string{exact + " ", strings.Replace(usageSample, "worker-a", "/missing/private", 1), strings.TrimSuffix(usageSample, "}") + `,"notes":"private"}`} {
		cmd := c.cmd("usage-add", "--session-id", c.id, "-", "--json")
		cmd.Stdin = strings.NewReader(raw)
		if out, err := cmd.Output(); err == nil || len(out) != 0 {
			t.Fatal(err, string(out))
		}
	}
	failure(t, c.cmd("usage-add", strings.Replace(usageSample, "37", "38", 1), "--session-id", c.id), "conflict")
	if after := c.run("session-history", "--json"); before != after {
		t.Fatal(after)
	}
	var h rpc.History
	raw := c.run("session-history", "--commands", "--json")
	if err := json.Unmarshal([]byte(raw), &h); err != nil || strings.Contains(raw, "private") || strings.Contains(raw, "request-42") {
		t.Fatal(raw, err)
	}
	var outcomes []string
	for _, row := range h.Commands.Rows {
		if row.Command == "usage-add" {
			outcomes = append(outcomes, row.Origin+"/"+row.Outcome)
		}
	}
	if strings.Join(outcomes, " ") != "server/succeeded server/succeeded client/rejected client/rejected client/rejected server/rejected" {
		t.Fatal(outcomes)
	}
}

func TestUsageScopes(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("plan-draft")
	c.run("task-add", "--summary", "Draft")
	active := strings.Replace(usageSample, `"task_id":6,"step_id":1`, `"task_id":1`, 1)
	c.run("usage-add", active)
	c.reject("superseded", "usage-add", strings.NewReplacer("request-42", "stale", `"revision":1`, `"revision":3`).Replace(active))
	c.reject("task not found", "usage-add", strings.NewReplacer("request-42", "draft-only", `"task_id":1`, `"task_id":2`).Replace(active))
	c.run("plan-discard", "--revision", "3")
	c.run("task-done", "1")
	c.run("task-add", "--review-task", "--summary", "Review")
	step := c.startRound(3, "Review")
	report := strings.NewReplacer(`"task_id":1`, fmt.Sprintf(`"step_id":%d`, step), "request-42", "review").Replace(active)
	c.run("usage-add", report)
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	attempt := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "4", "--actor", "lead"))
	c.run("usage-add", strings.NewReplacer(`"task_id":1`, `"task_id":4,"step_id":`+attempt, "request-42", "delivery").Replace(active))
}

func TestUsageWorkflowIsolation(t *testing.T) {
	var requests atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer target.Close()
	for _, telemetry := range []bool{false, true} {
		cmd, _ := sessionServer(t)
		id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "reader", "--issue", target.URL, "--branch", "demo", "--working-tree", "/missing/checkout")))
		c := editorCLI{t, cmd, id}
		c.stream("plan-import", "# Goal\n## Task 6 Work")
		c.run("plan-approve", "--revision", "1")
		c.run("step-start", "work", "--task-id", "6")
		c.run("step-finish", "1", "--outcome", "succeeded")
		c.run("task-done", "6")
		snapshot := func() string {
			return c.run("session-history", "--json") + c.run("session-status", "--json") + c.run("session-next", "--json") + c.run("session-export", "--json")
		}
		before := snapshot()
		if telemetry {
			c.run("usage-add", usageSample)
			c.run("usage-add", usageSample)
			c.reject("conflict", "usage-add", strings.Replace(usageSample, "37", "38", 1))
		}
		if after := snapshot(); before != after || strings.Contains(after, "request-42") {
			t.Fatal(after)
		}
		c.expectNext("review")
		c.run("session-review", bindSnapshot(approvalReport, "A"))
		c.expectNext("session-finish")
		c.run("session-finish")
		output(t, c.cmd("server-stop"))
	}
	if requests.Load() != 0 {
		t.Fatal(requests.Load())
	}
}
