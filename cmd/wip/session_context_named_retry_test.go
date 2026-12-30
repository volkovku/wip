package main_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionContextVerifyNamedRetry(t *testing.T) {
	type measurement struct {
		calls    int
		bytes    int64
		ids      []int64
		outcomes []string
		action   string
		pending  int
	}
	var runs [2]measurement
	for i := range runs {
		result := &runs[i]
		c := newEditor(t, "# Reader\n## Checks\n- Build\n## Task 1 Resize")
		defer output(t, c.cmd("server-stop"))
		c.run("plan-approve", "--revision", "1")
		c.run("task-done", "1")
		c.saveSnapshot(0, "A")
		const name = "Final testing #2"
		var expected []rpc.ContextNamedStep
		var checkEvent int64
		read := func() (rpc.SessionContext, []int64) {
			t.Helper()
			var ctx rpc.SessionContext
			var open []int64
			var recent []rpc.ContextNamedStep
			var passed int64
			if i == 0 {
				ctx = c.context()
				for _, event := range c.namedHistory().Events {
					switch event.Kind {
					case "step-started":
						if event.Actor != "" || event.TaskID != nil || event.StepID == nil {
							t.Fatal(event)
						}
						open = append(open, *event.StepID)
					case "step-finished":
						if event.StepID == nil || !slices.Contains(open, *event.StepID) {
							t.Fatal(event)
						}
						open = slices.DeleteFunc(open, func(id int64) bool { return id == *event.StepID })
						recent = append([]rpc.ContextNamedStep{{StepID: *event.StepID, Name: name, State: "finished", Outcome: event.Outcome}}, recent...)
					case "session-verify":
						if event.CheckReport.Name != "Build" || event.CheckReport.Outcome != "passed" {
							t.Fatal(event)
						}
						passed = event.ID
					}
				}
			} else {
				ctx = c.view("verify")
				v := ctx.View.Verify
				if v.NamedSteps == nil || len(ctx.View.Omitted) != 0 || len(v.Session) != 1 || v.Session[0].Name != "Build" {
					t.Fatal(v)
				}
				for _, step := range v.NamedSteps.Open {
					if step.Name != name || step.TaskID != nil {
						t.Fatal(step)
					}
					open = append(open, step.StepID)
				}
				recent = v.NamedSteps.Recent
				passed = v.Session[0].EventID
			}
			if ctx.SessionID != c.id || ctx.State != "open" || *ctx.Revision != 1 || *ctx.Approval != "approved" || ctx.Draft != nil || ctx.Source == nil || ctx.Source.Revision != "base" || ctx.Source.Digest != "A" || passed != checkEvent || !slices.Equal(recent, expected) {
				t.Fatal(ctx, recent, passed)
			}
			return ctx, open
		}
		before, open := read()
		if len(open) != 0 || before.Action != "verify" || before.Checks.Pending != 1 {
			t.Fatal(before, open)
		}
		for attempt, outcome := range []string{"interrupted", "failed", "succeeded"} {
			id := c.namedStart(name)
			if slices.Contains(result.ids, id) {
				t.Fatal("duplicate ID", id)
			}
			result.ids = append(result.ids, id)
			after, active := read()
			if len(active) != 1 || active[0] != id || after.Action != "verify" || after.Checks.Pending != 1 {
				t.Fatal(after, active)
			}
			// Treat the first reply as lost. Only the test oracle retains
			// its ID, and the worker uses the newly observed open ID.
			if attempt == 0 && i == 1 && recoverNamedStep(before, after, name, 0) != active[0] {
				t.Fatal("failed to recover the lost reply")
			}
			if outcome == "succeeded" {
				checkEvent = c.reviewEvent("session-verify", earlyPassForBuild())
				ready, stillOpen := read()
				if ready.Action != "review" || ready.Checks.Pending != 0 || !slices.Equal(stillOpen, active) {
					t.Fatal(ready, stillOpen)
				}
			}
			c.run("step-finish", fmt.Sprint(active[0]), "--outcome", outcome)
			expected = append([]rpc.ContextNamedStep{{StepID: active[0], Name: name, State: "finished", Outcome: outcome}}, expected...)
			before, open = read()
			if len(open) != 0 {
				t.Fatal(open)
			}
			result.outcomes = append(result.outcomes, outcome)
		}
		result.action, result.pending = before.Action, before.Checks.Pending
		var starts, finishes, checks int
		for _, row := range c.namedHistory("--commands").Commands.Rows {
			if row.Retrospective {
				continue
			}
			if row.Outcome != "succeeded" || row.ResponseBytes == nil {
				t.Fatal(row)
			}
			switch row.Command {
			case "session-context", "session-history":
				if i == 1 && row.Command == "session-history" {
					t.Fatal("full history on verification path")
				}
				result.calls++
				result.bytes += *row.ResponseBytes
			case "step-start":
				if starts >= len(result.ids) || row.StepID == nil || *row.StepID != result.ids[starts] {
					t.Fatal(row)
				}
				starts++
			case "step-finish":
				if finishes >= starts || row.StepID == nil || *row.StepID != result.ids[finishes] {
					t.Fatal(row)
				}
				finishes++
			case "session-verify":
				checks++
			}
		}
		if starts != 3 || finishes != 3 || checks != 1 || result.calls != 8*(2-i) || result.bytes <= 0 {
			t.Fatal(starts, finishes, checks, result)
		}
	}
	old, updated := runs[0], runs[1]
	if !reflect.DeepEqual(old.ids, updated.ids) || !slices.Equal(old.outcomes, updated.outcomes) || old.action != updated.action || updated.action != "review" || old.pending != 0 || updated.pending != 0 {
		t.Fatal(runs)
	}
	t.Logf("history %d reads %d bytes, verify %d reads %d bytes, IDs %v outcomes %v", old.calls, old.bytes, updated.calls, updated.bytes, updated.ids, updated.outcomes)
}

func earlyPassForBuild() string {
	return strings.Replace(earlyPass, "go test ./ui", "Build", 1)
}
