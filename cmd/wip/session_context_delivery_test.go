package main_test

import (
	"crypto/sha256"
	"fmt"
	"github.com/volkovku/wip/internal/rpc"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSessionContextDelivery(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	const destination = "/missing/target"
	clean := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", destination)
	got := c.view("delivery", "--task-id", "1")
	d := got.View.Delivery
	if got.Action != "step-start" || got.Task.TaskID != 1 || d == nil || d.ReviewID != clean || d.Destination != destination || d.Apply.TaskID != 2 || d.Testing.TaskID != 3 || d.Testing.Status != "blocked" {
		t.Fatal(got, d)
	}
	if contract := c.view("task", "--task-id", "3").View.Contract; !slices.Equal(contract.Requires, []int64{2}) || !slices.Equal(contract.UnmetPrerequisites, []int64{2}) {
		t.Fatal(contract)
	}
	ordinary := strings.TrimSpace(c.run("step-start", "Apply changes"))
	c.run("step-finish", ordinary, "--outcome", "succeeded")
	for i, outcome := range []string{"failed", "cancelled", "interrupted", "succeeded"} {
		id := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"))
		got = c.view("delivery")
		d = got.View.Delivery
		if got.Action != "step-finish" || got.Actor != "lead" || d.Apply.Status != "active" || fmt.Sprint(d.Apply.Attempt.StepID) != id || d.Apply.Attempt.Actor != "lead" || len(d.Apply.Previous) != i {
			t.Fatal(got, d)
		}
		if i == 0 {
			output(t, c.cmd("server-stop"))
			output(t, c.cmd("server-start"))
			if !reflect.DeepEqual(got, c.view("delivery")) {
				t.Fatal("restart changed delivery")
			}
			c.run("session-pause", "--reason", "Wait")
			if paused := c.view("delivery"); paused.Action != "session-resume" || paused.View.Delivery.Apply.Status != "active" {
				t.Fatal(paused)
			}
			c.run("session-resume")
		}
		c.run("step-finish", id, "--outcome", outcome)
		got = c.view("delivery")
		d = got.View.Delivery
		if d.Apply.Attempt.Outcome != outcome || fmt.Sprint(d.Apply.Attempt.StepID) != id || d.Apply.Attempt.Actor != "lead" {
			t.Fatal(d)
		}
	}
	if got.Action != "step-start" || got.DeliveryTask.TaskID != 3 || d.Testing.Status != "open" || d.Apply.Status != "closed" || d.Apply.Previous[0].Outcome != "interrupted" || d.Apply.Previous[1].Outcome != "cancelled" || d.Apply.Previous[2].Outcome != "failed" {
		t.Fatal(got, d)
	}
	if text := c.run("session-context", "--view", "delivery"); !strings.Contains(text, "Destination testing") || !strings.Contains(text, "interrupted") || !strings.Contains(text, "failed") {
		t.Fatal(text)
	}
	c.run("task-reopen", "1", "--reason", "Repeat checks")
	if stale := c.view("delivery"); stale.View.Delivery != nil || stale.Action != "start" {
		t.Fatal(stale)
	}
	c.run("task-done", "1")
	second := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", destination)
	d = c.view("delivery").View.Delivery
	if d.ReviewID != second || d.Apply.TaskID != 4 || d.Testing.TaskID != 5 || len(d.Apply.Previous) != 0 {
		t.Fatal(d)
	}
	c.saveSnapshot(0, "C")
	if got := c.view("delivery"); got.View.Delivery != nil || got.Action != "review" {
		t.Fatal(got)
	}
}

func TestSessionContextDeliveryBounds(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", strings.Repeat("<界", 4000))
	got := c.view("delivery")
	if got.View.Delivery == nil || got.View.Delivery.Destination != "" || got.View.Omitted["destination"] != 1 || len(got.View.FollowUp) == 0 {
		t.Fatal(got)
	}
}

func TestSessionContextDeliveryQuestions(t *testing.T) {
	for _, status := range []string{"open", "active"} {
		t.Run(status, func(t *testing.T) {
			c := newEditor(t, "# Reader\n## Task 1 Resize")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
			apply := []string{"step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead"}
			var step string
			if status == "active" {
				step = strings.TrimSpace(c.run(apply...))
			}
			c.stream("plan-import", questionPlan)
			for _, action := range []string{"answer", "revise"} {
				if action == "revise" {
					req := c.answerRequest(c.answerOrigin(), "2", answerBody)
					req.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 2 1 pending "))))
					if status := postAnswers(req); status != 204 {
						t.Fatal(status)
					}
				}
				c.expectNext(action, `"delivery_task":`, `"status":"`+status+`"`)
				for _, got := range []rpc.SessionContext{c.context(), c.view("delivery")} {
					if got.Action != action || got.Draft.Revision != 2 || *got.Revision != 1 || got.DeliveryTask.TaskID != 2 || got.DeliveryTask.Status != status || got.DeliveryTask.Delivery.ReviewID <= 0 {
						t.Fatal(got)
					}
					if got.View != nil && (got.View.Delivery.Apply.Status != status || got.View.Delivery.Testing.Status != "blocked") {
						t.Fatal(got)
					}
				}
				if status == "active" {
					c.reject("stale", "step-finish", step, "--outcome", "succeeded")
				} else {
					c.reject("", apply...)
				}
			}
			c.run("plan-discard", "--revision", "2")
			if status == "active" {
				c.expectNext("step-finish", step)
			} else {
				c.expectNext("step-start")
			}
		})
	}
}
