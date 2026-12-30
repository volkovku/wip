package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionContextHandoff(t *testing.T) {
	for _, fixture := range []string{"small", "large", "oversized"} {
		t.Run(fixture, func(t *testing.T) {
			var totals [2]struct {
				calls     int
				bytes     int64
				taskBytes int64
			}
			for index := range totals {
				enhanced := index == 1
				plan := "# Preserve focus\n## Requirement 1\nKeep navigation local\n## Checks\n- go test ./...\n## Task 1 Resize\nRetain the selected link\n### Checks\n- go test ./ui\n"
				if fixture == "oversized" {
					plan = strings.Replace(plan, "Retain the selected link", strings.Repeat("Keep the link visible in this layout. ", 500), 1)
				}
				last := 1
				if fixture == "large" {
					for i := 2; len(plan) < 1000*1024; i++ {
						last = i
						plan += fmt.Sprintf("\n## Task %d Review reader layout %d\n", i, i) + strings.Repeat("Keep the selected link visible after changing the window width. ", 1000) + "\n"
					}
				}
				t.Logf("import %d bytes", len(plan))
				c := newEditor(t, plan)
				defer output(t, c.cmd("server-stop"))
				c.run("plan-approve", "--revision", "1")
				for i := 2; i <= last; i++ {
					c.run("task-done", fmt.Sprint(i))
				}
				checkpoint := c.saveSnapshot(0, "A")
				read := func(target any, args ...string) {
					t.Helper()
					raw := c.run(append(args, "--json")...)
					if err := json.Unmarshal([]byte(raw), target); err != nil {
						t.Fatal(err)
					}
				}
				context := func(action string, pending int, source string, views ...string) rpc.SessionContext {
					t.Helper()
					var got rpc.SessionContext
					if enhanced && len(views) > 0 && views[0] != "" {
						got = c.view(views[0])
					} else {
						got = c.context()
					}
					if got.SessionID != c.id || got.ProjectID != "editor" || got.Branch != "demo" || got.WorkingTree != "/missing" || got.Revision == nil || *got.Revision != 1 || *got.Approval != "approved" || got.Draft != nil || got.State != "open" || got.Action != action || got.Checks.Pending != pending || got.Source == nil || got.Source.Digest != source || got.Source.Revision != "base" || got.Checkpoint.EventID != checkpoint || got.Checkpoint.Revision != 1 || got.Checkpoint.BaseCommit != "base" || got.Checkpoint.VerifiedDigest != source || got.Checkpoint.VerifiedSnapshot != "/missing/"+source || got.Checkpoint.Blocker != "" || len(got.Truncated) != 0 || got.OmittedBlockers != 0 || got.OmittedClaims != 0 {
						t.Fatal(got)
					}
					return got
				}
				pickup := context("start", 1, "A", "task")
				if pickup.Task.TaskID != 1 || pickup.Task.Claim != nil || pickup.Task.Version <= 0 || pickup.Actor != "agent" || pickup.Task.Status != "open" {
					t.Fatal(pickup)
				}
				var detail rpc.TaskDetail
				var shared []rpc.Rule
				if enhanced {
					contract := pickup.View.Contract
					if contract.TaskID != 1 || contract.Revision != 1 || len(contract.Checks) != 1 || contract.Checks[0] != "go test ./ui" || len(contract.SessionChecks) != 1 || contract.SessionChecks[0] != "go test ./..." {
						t.Fatal(contract)
					}
					shared = contract.SharedRequirements
					detail.Details = contract.Details
					if fixture == "oversized" {
						if pickup.View.Omitted["details"] != 1 || len(pickup.View.FollowUp) != 1 {
							t.Fatal(pickup.View)
						}
						read(&detail, "task-show", "1")
					} else if len(pickup.View.Omitted) != 0 {
						t.Fatal(pickup.View.Omitted)
					}
				} else {
					var scope rpc.PlanScope
					read(&scope, "plan-show", "--revision", "1")
					if scope.SessionID != c.id || scope.Revision != 1 || scope.Approval != "approved" || len(scope.SessionChecks) != 1 || scope.SessionChecks[0] != "go test ./..." {
						t.Fatal(scope)
					}
					shared = scope.SharedRequirements
					read(&detail, "task-show", "1")
				}
				if detail.TaskID != 0 && (detail.SessionID != c.id || detail.TaskID != 1 || *detail.Revision != 1 || *detail.Approval != "approved" || detail.Version != pickup.Task.Version || detail.Checks == nil || *detail.Checks != "- go test ./ui") {
					t.Fatal(detail)
				}
				if len(shared) != 1 || shared[0].Text != "Keep navigation local" || !strings.Contains(plan, detail.Details) || detail.Details == "" {
					t.Fatal(pickup)
				}
				claim := strings.TrimSpace(c.run("task-start", "1", "--actor", "Ada", "--if-version", fmt.Sprint(pickup.Task.Version)))
				active := context("continue", 1, "A")
				output(t, c.cmd("server-stop"))
				output(t, c.cmd("server-start"))
				resumed := context("continue", 1, "A")
				for _, got := range []rpc.SessionContext{active, resumed} {
					if got.Task.TaskID != 1 || got.Actor != "Ada" || got.Task.Claim.Actor != "Ada" || fmt.Sprint(got.Task.Claim.StepID) != claim || got.Task.Version != active.Task.Version {
						t.Fatal(got)
					}
				}
				c.run("task-check", "1", earlyPass, "--if-version", fmt.Sprint(resumed.Task.Version))
				current := context("continue", 1, "A")
				if current.Task.TaskID != 1 || current.Task.Claim.Actor != "Ada" || fmt.Sprint(current.Task.Claim.StepID) != claim || current.Task.Version <= resumed.Task.Version {
					t.Fatal(current)
				}
				c.run("task-done", "1", "--actor", "Ada", "--if-version", fmt.Sprint(current.Task.Version))
				suite := strings.Replace(earlyPass, "./ui", "./...", 1)
				verify := func(pending int, source string) {
					t.Helper()
					action := "review"
					if pending > 0 {
						action = "verify"
					}
					got := context(action, pending, source, "verify")
					if got.Checks.Required != 1 || got.Actor != "agent" || got.Task != nil || pending > 0 && (got.Checks.First == nil || got.Checks.First.Name != "go test ./..." || got.Checks.First.Outcome != "missing") {
						t.Fatal(got)
					}
					if enhanced {
						checks := got.View.Verify
						if len(checks.Session) != 1 || checks.Session[0].Name != "go test ./..." || (checks.Session[0].EventID == 0) != (pending == 1) {
							t.Fatal(checks)
						}
					} else {
						var checks struct {
							Revision  int64
							Approval  string
							SessionID string `json:"session_id"`
							Checks    []string
						}
						read(&checks, "check-list")
						if checks.SessionID != c.id || checks.Revision != 1 || checks.Approval != "approved" || len(checks.Checks) != 1 || checks.Checks[0] != "go test ./..." {
							t.Fatal(checks)
						}
					}
				}
				verify(1, "A")
				c.run("session-verify", suite)
				verify(0, "A")
				// Each decision requires the readiness guard's compact read plus
				// confirmation of the live recommendation in either workflow.
				ready := func(source string, marker int64) {
					t.Helper()
					guard := context("review", 0, source)
					if guard.Checks.First != nil || guard.ReviewTaskID != marker || guard.Actor != "agent" || guard.Checkpoint.Revision != 1 || guard.State != "open" || guard.Checkpoint.Blocker != "" {
						t.Fatal(guard)
					}
					var next rpc.SessionNext
					read(&next, "session-next")
					if next.SessionID != c.id || next.ProjectID != "editor" || next.Revision == nil || *next.Revision != 1 || *next.Approval != "approved" || next.Action != "review" || next.Actor != "agent" || next.Draft != nil || next.ReviewTaskID != marker {
						t.Fatal(next)
					}
					if marker != 0 && (next.ReviewAttempt == nil || next.ReviewAttempt.Actor != "review" || next.ReviewAttempt.StepID != guard.Task.ReviewAttempt.StepID) {
						t.Fatal(next)
					}
				}
				ready("A", 0)
				decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
				c.run("correction-add", reviewBatch(decision))
				for i, name := range []string{"second", "first"} {
					c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(2-i), "--summary", name)
				}
				var cp rpc.CheckpointResult
				read(&cp, "checkpoint-show")
				if cp.SessionID != c.id || cp.Report.Revision != 1 || cp.Report.BaseCommit != "base" || cp.EventID != checkpoint || cp.Report.VerifiedDigest != "A" || cp.LatestReview.Decision != "changes_requested" {
					t.Fatal(cp)
				}
				checkpoint = c.saveSnapshot(checkpoint, "B")
				marker := func(id int64, action, actor string) rpc.TaskDetail {
					t.Helper()
					pending := 1
					if action == "review" {
						pending = 0
					}
					// The complete marker and finding were read at pickup. The post-start
					// refresh only needs the compact recommendation, claim and attempt.
					view := "review"
					if actor != "" {
						view = ""
					}
					got := context(action, pending, "B", view)
					if got.ReviewTaskID != id || got.Task.TaskID != id || !got.Task.ReviewTask || got.Task.Claim != nil || got.Task.ReviewSuperseded || got.Actor != "agent" || got.Task.Version <= 0 || action == "correct" && got.Task.ReviewID != decision {
						t.Fatal(got)
					}
					if enhanced {
						if actor != "" {
							if got.Task.ReviewAttempt == nil || got.Task.ReviewAttempt.Actor != actor || got.Task.ReviewAttempt.StepID <= 0 || got.Task.Status != "active" {
								t.Fatal(got)
							}
							return rpc.TaskDetail{TaskSummary: got.Task.TaskSummary}
						}
						r := got.View.Review
						m := r.Round
						if action == "correct" {
							if r.DecisionID != decision || r.Decision != "changes_requested" {
								t.Fatal(r)
							}
							for _, f := range r.Findings {
								if f.Number == got.Task.Finding {
									m = f.Marker
								}
							}
						} else if len(r.Verification) != 1 {
							t.Fatal(r)
						}
						if m == nil || m.TaskID != id || m.Status != got.Task.Status || m.Superseded {
							t.Fatal(r)
						}
						return rpc.TaskDetail{TaskSummary: got.Task.TaskSummary}
					}
					var next rpc.SessionNext
					read(&next, "session-next")
					var task rpc.TaskDetail
					read(&task, "task-show", fmt.Sprint(id))
					if next.ReviewTaskID != id || got.ReviewTaskID != id || next.Action != action || task.TaskID != id || !task.ReviewTask || task.Claim != nil || task.ReviewSuperseded || task.Version != got.Task.Version || task.Status != got.Task.Status || task.ReviewID != got.Task.ReviewID || task.Finding != got.Task.Finding {
						t.Fatal(task)
					}
					if actor != "" && (task.ReviewAttempt == nil || task.ReviewAttempt.Actor != actor || task.ReviewAttempt.StepID != next.ReviewAttempt.StepID) {
						t.Fatal(task)
					}
					return task
				}
				for i, name := range []string{"second", "first"} {
					id := int64(last + 1 + i)
					report := correctionPass(decision, 2-i, name)
					for attempt := 0; attempt < 2; attempt++ {
						task := marker(id, "correct", "")
						if task.ReviewID != decision || task.Finding != int64(2-i) || task.Status != "open" || attempt == 1 && task.ReviewAttempt.Outcome != "failed" {
							t.Fatal(task)
						}
						step := strings.TrimSpace(c.run("step-start", name, "--review-task", fmt.Sprint(id), "--actor", "tdd"))
						if active := marker(id, "correct", "tdd"); active.Status != "active" || fmt.Sprint(active.ReviewAttempt.StepID) != step {
							t.Fatal(active)
						}
						if i == 0 && attempt == 0 {
							c.run("correction-check", strings.Replace(report, "passed", "failed", 1))
							continue
						}
						c.run("correction-check", report)
						break
					}
				}
				verify(1, "B")
				c.run("session-verify", strings.Replace(suite, "\"A\"", "\"B\"", 1))
				verify(0, "B")
				c.run("task-add", "--review-task", "--summary", "Full review")
				marker(int64(last+3), "review", "")
				round := strings.TrimSpace(c.run("step-start", "Full review", "--review-task", fmt.Sprint(last+3), "--actor", "review"))
				if active := marker(int64(last+3), "review", "review"); fmt.Sprint(active.ReviewAttempt.StepID) != round {
					t.Fatal(active)
				}
				ready("B", int64(last+3))
				clean := c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"), "--delivery", "/missing/target")
				delivery := func(id int64, action, outcome string, step ...string) {
					t.Helper()
					view := "delivery"
					if action == "step-finish" {
						view = ""
					}
					got := context(action, 0, "B", view)
					if got.DeliveryTask.TaskID != id || got.DeliveryTask.Delivery.ReviewID != clean || got.DeliveryTask.Delivery.Destination != "/missing/target" || got.DeliveryTask.Delivery.Outcome != outcome {
						t.Fatal(got)
					}
					if action == "step-finish" {
						actor := "lead"
						if id == int64(last+5) {
							actor = "tdd"
						}
						if got.Actor != actor || got.DeliveryTask.Delivery.Actor != actor || fmt.Sprint(got.DeliveryTask.Delivery.StepID) != step[0] || got.DeliveryTask.Status != "active" {
							t.Fatal(got)
						}
					}
					if enhanced {
						if action == "step-finish" {
							return
						}
						d := got.View.Delivery
						if d.ReviewID != clean || d.Destination != "/missing/target" || d.Apply.TaskID != int64(last+4) || d.Testing.TaskID != int64(last+5) {
							t.Fatal(d)
						}
						item := d.Apply
						if id == d.Testing.TaskID {
							item = d.Testing
							if d.Apply.Status != "closed" {
								t.Fatal(d)
							}
						}
						if item.Status != got.DeliveryTask.Status || item.Attempt != nil && (item.Attempt.StepID != got.DeliveryTask.Delivery.StepID || item.Attempt.Actor != got.DeliveryTask.Delivery.Actor || item.Attempt.Outcome != outcome) {
							t.Fatal(item)
						}
						return
					}
					var list rpc.TaskList
					read(&list, "task-list")
					var next rpc.SessionNext
					read(&next, "session-next")
					if got.DeliveryTask.TaskID != id || next.DeliveryTask.TaskID != id || next.DeliveryTask.Delivery.ReviewID != clean || next.DeliveryTask.Delivery.Outcome != outcome || next.DeliveryTask.Delivery.Destination != "/missing/target" || list.Tasks[id-1].TaskID != id || list.Tasks[id-1].Delivery.StepID != next.DeliveryTask.Delivery.StepID {
						t.Fatal(got)
					}
				}
				delivery(int64(last+4), "step-start", "")
				for _, outcome := range []string{"failed", "succeeded"} {
					step := strings.TrimSpace(c.run("step-start", "Apply changes", "--delivery-task", fmt.Sprint(last+4), "--actor", "lead"))
					delivery(int64(last+4), "step-finish", "", step)
					c.run("step-finish", step, "--outcome", outcome)
					if outcome == "failed" {
						delivery(int64(last+4), "step-start", "failed")
					}
				}
				delivery(int64(last+5), "step-start", "")
				step := strings.TrimSpace(c.run("step-start", "Destination testing", "--delivery-task", fmt.Sprint(last+5), "--actor", "tdd"))
				delivery(int64(last+5), "step-finish", "", step)
				c.run("step-finish", step, "--outcome", "succeeded")
				context("session-finish", 0, "B")
				var journal rpc.History
				read(&journal, "session-history", "--commands")
				var calls int
				var bytes int64
				byCommand := map[string]int{}
				for _, row := range journal.Commands.Rows {
					switch row.Command {
					case "session-context", "task-show", "plan-show", "check-list", "checkpoint-show", "session-next", "task-list", "session-history", "plan-export":
						if row.Retrospective {
							continue
						}
						if row.ResponseBytes == nil || row.Outcome != "succeeded" {
							t.Fatal(row)
						}
						calls++
						byCommand[row.Command]++
						bytes += *row.ResponseBytes
						if row.Command == "task-show" {
							totals[index].taskBytes += *row.ResponseBytes
						}
					}
				}
				t.Logf("journal %v", byCommand)
				if byCommand["session-next"] < 2 || byCommand["session-context"] < 25 || byCommand["checkpoint-show"] != 1 || enhanced && fixture == "oversized" && byCommand["task-show"] != 1 {
					t.Fatal(byCommand)
				}
				totals[index].calls = calls
				totals[index].bytes = bytes
			}
			old, updated := totals[0], totals[1]
			t.Logf("old %d reads %d bytes, views %d reads %d bytes, savings %.2f%% reads %.2f%% bytes", old.calls, old.bytes, updated.calls, updated.bytes, 100*float64(old.calls-updated.calls)/float64(old.calls), 100*float64(old.bytes-updated.bytes)/float64(old.bytes))
			if fixture == "oversized" {
				t.Logf("mandatory task-show retrieval %d encoded bytes", updated.taskBytes)
				if updated.taskBytes == 0 {
					t.Fatal("missing full retrieval")
				}
			}
			if fixture != "oversized" && (3*updated.calls > 2*old.calls || 3*updated.bytes > 2*old.bytes) {
				t.Fatal("less than one third savings")
			}
		})
	}
}
