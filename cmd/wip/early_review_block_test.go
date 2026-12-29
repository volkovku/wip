package main_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPendingReviewBlocksLaterTasks(t *testing.T) {
	for _, tc := range []struct {
		name, dependency string
		claimed          bool
	}{
		{"independent", "", false},
		{"dependent", "\n### Requires\n- 9", false},
		{"claimed", "", true},
		{"claimed dependent", "\n### Requires\n- 9", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Task 9 First\n## Task 2 Later"+tc.dependency)
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "9")
			if tc.claimed {
				c.run("task-start", "2", "--actor", "Ada")
			}
			request := c.reviewEvent("task-review", "9", earlyRequest)
			c.expectNext("task-review", `"task_id":9`)
			before := c.run("session-history", "--json")
			task := c.run("task-show", "2", "--json")
			if tc.claimed && !strings.Contains(task, `"actor":"Ada"`) {
				t.Fatal(task)
			}
			hint := fmt.Sprintf("review #%d for task #9", request)
			c.reject(hint, "task-start", "2")
			c.reject(hint, "task-done", "2")

			var server struct{ Endpoint, Credential string }
			record, err := os.ReadFile(c.cmd("server-state").Dir + "/runtime/wip/server.json")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(record, &server); err != nil {
				t.Fatal(err)
			}
			params := rpc.TaskStartParams{SessionID: c.id, TaskID: 2}
			_, startErr := rpc.StartTask(t.Context(), server.Endpoint, server.Credential, params)
			_, doneErr := rpc.CompleteTask(t.Context(), server.Endpoint, server.Credential, rpc.TaskChange{TaskStartParams: params})
			for _, err := range []error{startErr, doneErr} {
				var rejection *rpc.Error
				if !errors.As(err, &rejection) || rejection.Code != rpc.CodeTaskBlocked || !strings.Contains(rejection.Message, hint) {
					t.Fatalf("expected %q, got %+v", hint, rejection)
				}
			}
			if after := c.run("session-history", "--json"); after != before {
				t.Fatal(after)
			}
			if after := c.run("task-show", "2", "--json"); after != task {
				t.Fatal(after)
			}
			var history rpc.History
			raw := c.run("session-history", "2", "--commands", "--json")
			if err := json.Unmarshal([]byte(raw), &history); err != nil || history.Commands == nil {
				t.Fatal(raw, err)
			}
			var rejected []string
			for _, row := range history.Commands.Rows {
				if row.Outcome == "rejected" {
					rejected = append(rejected, row.Command)
				}
			}
			if strings.Join(rejected, " ") != "task-start task-done task-start task-done" {
				t.Fatal(raw)
			}
			c.reviewEvent("task-review", "9", reviewReply(request, "A", "approved", "[]"))
			if !tc.claimed {
				c.run("task-start", "2")
			}
			c.run("task-done", "2")
		})
	}
}

func TestPendingReviewWithOtherBlockers(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Waiting\n## Task 3 Dependent\n### Requires\n- 2")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-block", "2", "--reason", "Waiting for input")
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.expectNext("task-review", `"task_id":1`)
	before := c.run("session-history", "--json")
	for _, task := range []string{"2", "3"} {
		for _, command := range []string{"task-start", "task-done"} {
			c.reject(fmt.Sprintf("review #%d for task #1", request), command, task)
		}
	}
	if after := c.run("session-history", "--json"); after != before {
		t.Fatal(after)
	}
	c.reject("version changed", "task-start", "2", "--if-version", "1")
	c.run("session-pause")
	c.reject("task blocked. Run wip task-show", "task-done", "3")
	c.run("session-resume")
	c.run("plan-reject", "--revision", "1", "--reason", "Reconsider")
	c.reject("approval", "task-start", "2")
	c.run("plan-approve", "--revision", "1")
	c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", "[]"))
	for _, task := range []string{"2", "3"} {
		for _, command := range []string{"task-start", "task-done"} {
			c.reject("task blocked. Run wip task-show", command, task)
		}
	}
	c.run("task-unblock", "2")
	c.run("task-done", "2")
	c.run("task-start", "3")
	c.run("task-done", "3")
}

func TestEarlyReviewBlockRecovery(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-start", "2", "--actor", "Ada")
	claim, live := taskWithoutWork(t, c.run("task-show", "2", "--json"))
	if live.RunningSince == "" {
		t.Fatal("missing live claim clock")
	}
	request := c.reviewEvent("task-review", "1", earlyRequest)
	var held rpc.WorkTime
	restart := func(parts ...string) {
		t.Helper()
		output(t, c.cmd("server-stop"))
		url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
		dashboardPage(t, url, 200, parts...)
	}
	blocked := func(review int64) {
		t.Helper()
		before := c.run("session-history", "--json")
		hint := fmt.Sprintf("review #%d for task #1", review)
		c.reject(hint, "task-start", "2")
		c.reject(hint, "task-done", "2")
		if after := c.run("session-history", "--json"); after != before {
			t.Fatal(after)
		}
		after, work := taskWithoutWork(t, c.run("task-show", "2", "--json"))
		if after != claim || work.RunningSince != "" || work.ElapsedUS < live.ElapsedUS || held != (rpc.WorkTime{}) && held != work {
			t.Fatal(after, work)
		}
		held = work
	}
	restart("Check &lt;resize&gt; selection", "Source digest · A")
	c.expectNext("task-review", `"task_id":1`)
	blocked(request)
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
	c.expectNext("correct", "Missing first case")
	blocked(decision)
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	restart("ui/first.go", "ui/second.go", "passed")
	c.expectNext("correct", "ui/first.go")
	blocked(decision)
	c.reviewEvent("correction-check", correctionPass(decision, 1, "first"))
	c.expectNext("task-review", "fresh")
	blocked(decision)
	next := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.reject("stale", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.reject("stale", "task-review", "1", reviewReply(next, "A", "approved", "[]"))
	c.expectNext("task-review", fmt.Sprintf("#%d", next))
	blocked(next)
	c.reviewEvent("task-review", "1", reviewReply(next, "B", "approved", "[]"))
	c.expectNext("continue", `"task_id":2`, "Ada")
	c.run("task-done", "2")
	c.expectNext("verify")
	c.run("session-verify", strings.NewReplacer("./ui", "./...", `"A"`, `"B"`).Replace(earlyPass))
	c.expectNext("review")
	c.reject("Review", "session-finish")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
}

func TestEarlyReviewBlockScope(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 10 Earlier\n## Task 3 Reviewed\n## Task 1 Later")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "3")
	c.reviewEvent("task-review", "3", earlyRequest)
	c.run("task-start", "10")
	c.run("task-done", "10")
	c.reject("for task #3", "task-start", "1")
	c.run("task-reopen", "3", "--reason", "Retry")
	c.run("task-done", "3")
	c.run("task-start", "1")
	c.reviewEvent("task-review", "3", earlyRequest)
	c.reject("for task #3", "task-done", "1")
	c.run("task-move", "3", "--position", "1")
	c.run("plan-approve", "--revision", "2")
	c.run("task-done", "1")
}
