package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Use real encoded output, including the comma and key, as the boundary.
// The multibyte and escaped characters change the wire length independently.
func TestSessionContextViewBudget(t *testing.T) {
	for _, name := range []string{"task", "verify", "review", "delivery"} {
		t.Run(name, func(t *testing.T) {
			observe := func(value string) (int, int) {
				t.Helper()
				c := newEditor(t, "")
				defer output(t, c.cmd("server-stop"))
				plan := "# Focus\n## Task 1 Resize"
				switch name {
				case "task":
					plan += "\n" + value
				case "verify":
					plan = "# Focus\n## Checks\n- " + value + "\n## Task 1 Resize"
				}
				id := strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "reader", "--issue", "Reader", "--branch", "demo", "--working-tree", "/missing")))
				session := editorCLI{t, c.cmd, id}
				session.stream("plan-import", plan)
				session.run("plan-approve", "--revision", "1")
				if name == "review" || name == "delivery" {
					session.run("task-done", "1")
				}
				if name == "review" {
					session.run("session-review", strings.Replace(bindSnapshot(changesReport, "A"), "Fix <resize>", value, 1))
				}
				if name == "delivery" {
					session.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", value)
				}
				raw := session.run("session-context", "--view", name, "--json")
				var fields map[string]json.RawMessage
				if err := json.Unmarshal([]byte(raw), &fields); err != nil {
					t.Fatal(err)
				}
				var section struct {
					Omitted  map[string]int
					FollowUp []string `json:"follow_up"`
				}
				if err := json.Unmarshal(fields["view"], &section); err != nil {
					t.Fatal(err)
				}
				size := len(fields["view"]) + len(`,"view":`)
				if size > 16384 || len(section.Omitted) > 0 && (len(section.FollowUp) == 0 || !strings.Contains(section.FollowUp[0], id)) {
					t.Fatal(size, section)
				}
				return size, len(section.Omitted)
			}
			seed := "/missing/<界"
			size, _ := observe(seed)
			value := seed + strings.Repeat("x", 16384-size)
			if size, n := observe(value); size != 16384 || n != 0 {
				t.Fatal(size, n)
			}
			if size, n := observe(value + "x"); n == 0 {
				t.Fatal(size, n)
			}
		})
	}
}

func TestSessionContextViewReviewOverflow(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", strings.Repeat("界", 6000))
	c.run("step-start", strings.Repeat("界", 6000), "--review-task", "3", "--actor", "review")
	got := c.view("review", "--task-id", "2")
	if got.View.Omitted["round"] != 1 || got.View.Review.RequestID != request || !strings.Contains(strings.Join(got.View.FollowUp, " "), "task-show 3 --session-id "+c.id) {
		t.Fatal(fmt.Sprint(got.View))
	}
}
