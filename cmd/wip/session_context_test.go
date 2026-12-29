package main_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) context(args ...string) rpc.SessionContext {
	c.t.Helper()
	var result rpc.SessionContext
	raw := c.run(append([]string{"session-context", "--json"}, args...)...)
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		c.t.Fatal(raw, err)
	}
	return result
}

func TestSessionContext(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Build\n- Firefox dashboard\n## Task 1 Resize\n## Task 2 Test\n## Task 3 Block")
	defer output(t, c.cmd("server-stop"))
	other := editorCLI{t, c.cmd, strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "other", "--issue", "Other", "--branch", "demo", "--working-tree", "/missing")))}
	if got := other.context(); got.Action != "import" || got.Task != nil || got.Revision != nil || got.ProjectID != "other" {
		t.Fatal(got)
	}
	other.reject("plan", "session-context", "--task-id", "1")
	c.reject("task not found", "session-context", "--task-id", "9")
	if got := c.context("--task-id", "2"); got.Action != "approve" || got.Task.TaskID != 2 || got.TaskID != nil || got.Checks.Pending != 2 {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "Ada")
	c.run("task-block", "3", "--reason", "Wait for details")
	c.run("plan-draft")
	event := c.reviewEvent("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/B","verified_digest":"B","task_id":1,"task_snapshot":"/missing/before","check_refs":["PRIVATE"],"environment":{},"next_action":"Run checks"}`)
	report := func(name, digest string) {
		c.run("session-verify", strings.NewReplacer("go test ./ui", name, `"source_digest":"A"`, `"source_digest":"`+digest+`"`).Replace(earlyPass))
	}
	report("Build", "B")
	report("Firefox", "B")
	report("Firefox dashboard", "A")
	before := c.run("session-history", "--json")
	raw := c.run("session-context", "--json")
	if strings.Contains(raw, "PRIVATE") || strings.Contains(raw, "latest_reports") || strings.Contains(raw, "Extra details") || raw != c.run("session-context", "--json") || before != c.run("session-history", "--json") {
		t.Fatal(raw)
	}
	if text := c.run("session-context"); !strings.Contains(text, "Firefox dashboard") || !strings.Contains(text, "Ada") || !strings.Contains(text, "/missing/B") || !strings.Contains(text, "Wait for details") {
		t.Fatal(text)
	}
	var next rpc.SessionNext
	var status rpc.SessionStatus
	var detail rpc.TaskDetail
	for arg, target := range map[string]any{"session-next": &next, "session-status": &status, "task-show": &detail} {
		args := []string{arg, "--json"}
		if arg == "task-show" {
			args = append(args, "1")
		}
		if err := json.Unmarshal([]byte(c.run(args...)), target); err != nil {
			t.Fatal(err)
		}
	}
	got := c.context()
	if got.SessionID != c.id || got.ProjectID != status.ProjectID || got.Branch != status.Branch || got.WorkingTree != status.WorkingTree || got.Action != next.Action || got.Actor != next.Actor || got.Reason != next.Reason || !reflect.DeepEqual(got.Draft, next.Draft) || got.Task.Version != detail.Version || !reflect.DeepEqual(got.Task.Claim, detail.Claim) || got.Blocked != 1 || got.Checkpoint.EventID != event || got.Checkpoint.TaskSnapshot != "/missing/before" || got.Source.Digest != "B" || got.Checks.Required != 2 || got.Checks.Pending != 1 || *got.Checks.First != (rpc.PendingCheck{Position: 2, Name: "Firefox dashboard", Outcome: "missing"}) {
		t.Fatal(raw)
	}
	if selected := c.context("--task-id", "3"); selected.Task.Status != "blocked" || *selected.TaskID != 1 || selected.Action != "continue" || selected.Task.TaskID != 3 {
		t.Fatal(selected)
	}
	c.run("session-pause", "--reason", "Waiting")
	paused := c.context()
	if paused.State != "paused" || paused.Action != "session-resume" || paused.Task.Claim.Actor != "Ada" || len(paused.Claims) != 1 {
		t.Fatal(paused)
	}
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if !reflect.DeepEqual(c.context(), paused) {
		t.Fatal("context changed on restart")
	}
	c.run("session-resume")
	c.run("plan-discard", "--revision", "2")
	c.run("task-done", "1")
	c.run("task-unblock", "3")
	c.run("task-done", "3")
	c.run("task-done", "2")
	if final := c.context(); final.Action != "verify" || !reflect.DeepEqual(final.Checks, got.Checks) || final.Task != nil {
		t.Fatal(final)
	}
	report("Firefox dashboard", "B")
	c.run("task-add", "--review-task", "--summary", "Review")
	if review := c.context(); review.Action != "review" || review.ReviewTaskID != 4 || review.Task.TaskID != 4 || review.Checks.Pending != 0 || review.Checks.First != nil {
		t.Fatal(review)
	}
	c.run("session-review", bindSnapshot(approvalReport, "B"), "--delivery", "/missing/target")
	if delivery := c.context(); delivery.Action != "step-start" || delivery.DeliveryTask.TaskID != 5 || delivery.Task.TaskID != 5 {
		t.Fatal(delivery)
	}
}

func TestSessionContextBounds(t *testing.T) {
	long := strings.Repeat("界", 1000)
	plan := "# Goal\n## Checks\n- " + long
	for i := 1; i <= 10; i++ {
		plan += fmt.Sprintf("\n## Task %d %s", i, long)
	}
	c := newEditor(t, plan)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	for i := 1; i <= 10; i++ {
		if i <= 5 {
			c.run("task-start", fmt.Sprint(i), "--actor", fmt.Sprintf("Agent%d", i))
		} else {
			c.run("task-block", fmt.Sprint(i), "--reason", "Waiting")
		}
	}
	raw := c.run("session-context", "--json")
	got := c.context()
	if len(raw) > 8192 || len(got.Claims) != 3 || got.OmittedClaims != 2 || len(got.Blockers) != 3 || got.OmittedBlockers != 2 || len(got.Truncated) == 0 || len(got.Checks.First.Name) > 259 || !strings.HasSuffix(got.Task.Summary, "…") {
		t.Fatal(raw)
	}
}

func TestSessionContextTerminal(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-block", "1", "--reason", "Wait\nfor input")
	got := c.run("session-context", "--task-id", "1")
	if !strings.Contains(got, "\nGoal\nRevision 1 · approved") || !strings.Contains(got, `Wait\nfor input`) || strings.Contains(got, "Wait\nfor input") || !strings.HasSuffix(got, "\n") {
		t.Fatal(got)
	}
}

func TestSessionContextFinished(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "B"))
	c.run("session-finish")
	if got := c.context(); got.Action != "finished" || got.State != "finished" || got.Task != nil || got.Completed != 1 || got.Source.Digest != "B" {
		t.Fatal(got)
	}
}
