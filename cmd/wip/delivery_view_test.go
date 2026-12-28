package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestDeliveryViews(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-add", "--review-task", "--summary", "Full review #1")
	const destination = "/missing/<target>"
	decision := c.reviewEvent("session-review", bindSnapshot(approvalReport, "A"), "--delivery", destination)
	page := strings.TrimSpace(output(t, c.cmd("server-start")))
	url := strings.TrimSuffix(page, "/rpc") + "/dashboard/session/" + c.id
	check := func(apply, test string, completed int) {
		t.Helper()
		var list rpc.TaskList
		raw := c.run("task-list", "--json")
		if err := json.Unmarshal([]byte(raw), &list); err != nil || len(list.Tasks) != 4 {
			t.Fatal(raw, err)
		}
		for i, status := range []string{apply, test} {
			task := list.Tasks[i+2]
			if task.TaskID != int64(i+3) || task.Status != status || task.Delivery == nil || task.Delivery.ReviewID != decision || task.Delivery.Destination != destination {
				t.Fatal(task)
			}
			if task.Delivery.Actor != "" {
				if _, err := time.Parse(time.RFC3339Nano, task.Delivery.StartedAt); err != nil {
					t.Fatal(err)
				}
			}
		}
		export := c.exportSession()
		if export.Next.Completed != completed || export.Next.Total != 4 || len(export.Tasks) != 4 || export.Tasks[2].Delivery == nil || strings.Contains(export.Plan.Markdown, "Apply changes") {
			t.Fatal(export)
		}
		if completed != 4 && export.Next.DeliveryTask == nil {
			t.Fatal(export.Next)
		}
		for _, args := range [][]string{{"task-list"}, {"session-export"}} {
			if text := c.run(args...); !strings.Contains(text, "Apply changes") || !strings.Contains(text, "Destination testing") || strings.Index(text, "Apply changes") > strings.Index(text, "Destination testing") {
				t.Fatal(text)
			}
		}
		dashboardPage(t, url, 200, "Apply changes", "Destination testing", "/missing/&lt;target&gt;", fmt.Sprintf("%d of 4 complete", completed))
	}
	check("open", "blocked", 2)
	apply := []string{"step-start", "Apply changes", "--delivery-task", "3", "--actor", "lead"}
	step := strings.TrimSpace(c.run(apply...))
	check("active", "blocked", 2)
	c.expectNext("step-finish", `"delivery_task":`, `"actor":"lead"`)
	dashboardPage(t, url, 200, `data-progress="3"`, "data-since=", "lead", "Active ·")
	c.run("step-finish", step, "--outcome", "failed")
	check("open", "blocked", 2)
	step = strings.TrimSpace(c.run(apply...))
	c.run("step-finish", step, "--outcome", "succeeded")
	check("closed", "open", 3)
	if text := c.run("task-show", "3"); !strings.Contains(text, "lead") || !strings.Contains(text, "succeeded") || !strings.Contains(text, destination) {
		t.Fatal(text)
	}
	step = strings.TrimSpace(c.run("step-start", "Destination testing", "--delivery-task", "4", "--actor", "tdd"))
	check("closed", "active", 3)
	dashboardPage(t, url, 200, "Closed ·", "Active ·", "tdd")
	c.run("step-finish", step, "--outcome", "succeeded")
	c.run("session-finish")
	check("closed", "closed", 4)
}
