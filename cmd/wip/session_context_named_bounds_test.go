package main_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionContextVerifyNamedBudget(t *testing.T) {
	observe := func(name string) int {
		t.Helper()
		c := newEditor(t, "# Reader\n## Task 1 Resize")
		defer output(t, c.cmd("server-stop"))
		c.run("plan-approve", "--revision", "1")
		id := c.namedStart(name)
		raw := c.run("session-context", "--view", "verify", "--json")
		var result struct{ View json.RawMessage }
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		size := len(result.View) + len(`,"view":`)
		if size > 16384 {
			t.Fatal(size)
		}
		v := c.view("verify").View
		if len(v.Omitted) == 0 {
			if len(v.Verify.NamedSteps.Open) != 1 || v.Verify.NamedSteps.Open[0].Name != name || v.Verify.NamedSteps.Open[0].StepID != id {
				t.Fatal(v)
			}
			return size
		}
		if v.Omitted["named_steps.open"] != 1 || len(v.Verify.NamedSteps.Open) != 0 || !strings.Contains(strings.Join(v.FollowUp, " "), "session-history --session-id "+c.id) {
			t.Fatal(v)
		}
		if text := c.run("session-context", "--view", "verify"); !strings.Contains(text, "Omitted named_steps.open · 1") || strings.Contains(text, "No open named steps") {
			t.Fatal(text)
		}
		return 0
	}
	seed := "Check <界\n\""
	name := seed + strings.Repeat("x", 16384-observe(seed))
	if observe(name) != 16384 || observe(name+"x") != 0 {
		t.Fatal("wrong encoded boundary")
	}
}

func TestSessionContextVerifyNamedOpenPriority(t *testing.T) {
	for _, checks := range []string{"", "\n### Checks\n- Build"} {
		c := newEditor(t, "# Reader\n## Task 1 Resize"+checks)
		defer output(t, c.cmd("server-stop"))
		c.run("plan-approve", "--revision", "1")
		previous := c.namedStart(strings.Repeat("y", 1024))
		c.run("step-finish", fmt.Sprint(previous), "--outcome", "failed")
		id := c.namedStart(strings.Repeat("x", 16000))
		view := c.view("verify").View
		steps := view.Verify.NamedSteps
		if len(steps.Open) != 1 || steps.Open[0].StepID != id || len(steps.Recent) != 0 ||
			len(view.Omitted) != 1 || view.Omitted["named_steps.recent"] != 1 ||
			len(view.FollowUp) != 1 || view.FollowUp[0] != "wip session-history --session-id "+c.id+" --json" ||
			(len(view.Verify.Task) == 1) != (checks != "") {
			t.Fatalf("checks %q, open %d, recent %d, omitted %v, follow-up %v", checks, len(steps.Open), len(steps.Recent), view.Omitted, view.FollowUp)
		}
	}
}

func TestSessionContextVerifyNamedCheckPriority(t *testing.T) {
	long := strings.Repeat("x", 60)
	for _, tc := range []struct {
		name, plan                  string
		size, session, task, recent int
	}{
		{"task", "## Task 1 Resize\n### Checks\n- " + long + "\n- A", 15830, 0, 2, 1},
		{"session", "## Checks\n- " + long + "\n- A\n## Task 1 Resize", 15830, 2, 0, 1},
		{"both", "## Checks\n- " + long + "\n## Task 1 Resize\n### Checks\n- A", 15830, 1, 1, 1},
		{"checks before finishes", "## Task 1 Resize\n### Checks\n- " + long + "\n- A", 15900, 0, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Reader\n"+tc.plan)
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			var newest int64
			for _, name := range []string{strings.Repeat("y", 1024), "y"} {
				newest = c.namedStart(name)
				c.run("step-finish", fmt.Sprint(newest), "--outcome", "failed")
			}
			id := c.namedStart(strings.Repeat("x", tc.size))
			view := c.view("verify").View
			steps := view.Verify.NamedSteps
			if len(steps.Open) != 1 || steps.Open[0].StepID != id ||
				len(view.Verify.Session) != tc.session || len(view.Verify.Task) != tc.task ||
				len(steps.Recent) != tc.recent || tc.recent > 0 && steps.Recent[0].StepID != newest ||
				len(view.Omitted) != 1 || view.Omitted["named_steps.recent"] != 2-tc.recent ||
				!slices.Equal(view.FollowUp, []string{"wip session-history --session-id " + c.id + " --json"}) {
				t.Fatalf("open %d, session %d, task %d, recent %d, omitted %v, recovery %v", len(steps.Open), len(view.Verify.Session), len(view.Verify.Task), len(steps.Recent), view.Omitted, view.FollowUp)
			}
		})
	}
}

func TestSessionContextVerifyNamedOmissionTotals(t *testing.T) {
	for _, tc := range []struct {
		name, checks string
		sizes        []int
		finished     bool
	}{
		{"oversized", "## Task 1 Resize\n### Checks\n- Build", []int{17000, 15950, 1}, false},
		{"many", "## Task 1 Resize\n### Checks\n- Build", nil, false},
		{"mixed", "## Checks\n- Pages\n## Task 1 Resize\n### Checks\n- Build", []int{17000, 15900, 1}, true},
		{"escaped", "## Checks\n- Build\n## Task 1 Resize", []int{17000, 15950, 1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, "# Reader\n"+tc.checks)
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.saveSnapshot(0, "A")
			if tc.finished {
				id := c.namedStart(strings.Repeat("y", 1024))
				c.run("step-finish", fmt.Sprint(id), "--outcome", "failed")
			}
			before := c.view("verify")
			var ids []int64
			if tc.name == "many" {
				for range 350 {
					ids = append(ids, c.namedStart("x"))
				}
			} else {
				ids = append(ids, c.namedStart(strings.Repeat("z", tc.sizes[0])))
				name := strings.Repeat("x", tc.sizes[1])
				if tc.name == "escaped" {
					name = strings.Repeat("<", 2658)
				}
				ids = append(ids, c.namedStart(name), c.namedStart("x"))
			}
			after := c.view("verify")
			v := after.View
			steps := v.Verify.NamedSteps
			// The CLI start replies supply the full population and order.
			// Compare every visible ID and count every absent one.
			if len(steps.Open) == 0 || len(steps.Open) >= len(ids) ||
				v.Omitted["named_steps.open"] != len(ids)-len(steps.Open) ||
				!slices.Contains(v.FollowUp, "wip session-history --session-id "+c.id+" --json") {
				t.Errorf("open %d/%d, omissions %v, routes %v", len(steps.Open), len(ids), v.Omitted, v.FollowUp)
			}
			for i, step := range steps.Open {
				if step.StepID != ids[len(ids)-1-i] {
					t.Fatal(step)
				}
			}
			if tc.name == "oversized" && (len(steps.Open) != 2 || len(v.Verify.Task) != 1) {
				t.Fatal("expected the two newest IDs and Build")
			}
			if tc.finished && (len(steps.Recent) != 0 || v.Omitted["named_steps.recent"] != 1 ||
				len(v.Verify.Session) != 1 || len(v.Verify.Task) != 1) {
				t.Fatal("expected both checks ahead of the finished attempt")
			}
			if match := recoverNamedStep(before, after, "x", 0); match != 0 {
				t.Errorf("unsafe recovery selected %d", match)
			}
			for _, row := range c.namedHistory("--commands").Commands.Rows {
				if row.Command == "step-finish" && !tc.finished {
					t.Fatal(row)
				}
			}
		})
	}
}

func TestSessionContextVerifyNamedMany(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	previous := c.namedStart("y")
	c.run("step-finish", fmt.Sprint(previous), "--outcome", "failed")
	var ids []int64
	for _, count := range []int{257, 320} {
		for len(ids) < count {
			ids = append(ids, c.namedStart("x"))
		}
		view := c.view("verify").View
		steps := view.Verify.NamedSteps
		if count == 257 && (len(steps.Open) != count || len(steps.Recent) != 1 || len(view.Omitted) != 0) {
			t.Errorf("open %d/%d, finished %d, omitted %v", len(steps.Open), count, len(steps.Recent), view.Omitted)
		}
		if count == 320 && (len(steps.Open) <= 257 || len(steps.Open)+view.Omitted["named_steps.open"] != count ||
			len(steps.Recent) != 0 || view.Omitted["named_steps.recent"] != 1) {
			t.Errorf("open %d/%d, finished %d, omitted %v", len(steps.Open), count, len(steps.Recent), view.Omitted)
		}
		for i, step := range steps.Open {
			if step.StepID != ids[count-1-i] {
				t.Fatal(step)
			}
		}
	}
}

func TestSessionContextVerifyNamedLarge(t *testing.T) {
	var plan strings.Builder
	plan.WriteString("# Reader\n## Checks\n")
	const checks = 260
	for i := range checks {
		fmt.Fprintf(&plan, "- Check %d <界\n", i)
	}
	plan.WriteString("## Task 1 Resize\n### Checks\n- Layout\n")
	for i := 2; i <= 17; i++ {
		fmt.Fprintf(&plan, "## Task %d Page\n%s\n", i, strings.Repeat("Read this page. ", 4000))
	}
	t.Logf("import %d bytes", plan.Len())
	c := newEditor(t, plan.String())
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	const count = 18
	name := strings.Repeat("Check <界\n", 42)
	ids := make([]int64, count)
	for i := range ids {
		ids[i] = c.namedStart(name)
	}
	for i := len(ids) - 1; i >= 0; i-- {
		c.run("step-finish", fmt.Sprint(ids[i]), "--outcome", "failed")
	}
	for range count {
		c.namedStart("Build", "--task-id", "1")
	}
	c.run("plan-draft")
	got := c.view("verify")
	v := got.View
	steps := v.Verify.NamedSteps
	if got.Draft == nil || got.Checks.Pending != checks || len(steps.Open) != count || len(v.Verify.Session) == 0 || len(v.Verify.Session)+v.Omitted["session"] != checks || len(steps.Recent)+v.Omitted["named_steps.recent"] != count || v.Omitted["named_steps.recent"] == 0 {
		t.Fatal(got.Checks, v.Omitted)
	}
	for i, step := range steps.Open {
		if step.TaskID == nil || *step.TaskID != 1 || step.Name != "Build" || i > 0 && step.StepID >= steps.Open[i-1].StepID {
			t.Fatal(step)
		}
	}
	for _, query := range []string{"plan-show --revision 1", "task-show 1", "session-history"} {
		if !strings.Contains(strings.Join(v.FollowUp, " "), query+" --session-id "+c.id) {
			t.Fatal(v.FollowUp)
		}
	}
	t.Logf("open %d, checks %d, recent %d, omitted %v", len(steps.Open), len(v.Verify.Session), len(steps.Recent), v.Omitted)
}

func TestSessionContextVerifyNamedFinishOrder(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	first := c.namedStart("Build")
	second := c.namedStart("Build")
	c.run("step-finish", fmt.Sprint(second), "--outcome", "failed")
	c.run("step-finish", fmt.Sprint(first), "--outcome", "interrupted")
	steps := c.view("verify").View.Verify.NamedSteps
	if len(steps.Open) != 0 || len(steps.Recent) != 2 || steps.Recent[0].StepID != first || steps.Recent[1].StepID != second || steps.Recent[0].Outcome != "interrupted" || steps.Recent[1].Outcome != "failed" {
		t.Fatal(steps)
	}
}

func TestSessionContextVerifyNamedRecovery(t *testing.T) {
	for _, scenario := range []string{"returned", "lost", "competing", "omitted", "stale", "truncated"} {
		t.Run(scenario, func(t *testing.T) {
			c := newEditor(t, "# Reader\n## Task 1 Resize")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			prefix := ""
			if scenario == "truncated" {
				prefix = strings.Repeat("x", 256)
			}
			cp := c.saveSnapshot(0, prefix+"A")
			const name = "Build"
			older := c.namedStart(name)
			c.namedStart(name, "--task-id", "1")
			before := c.view("verify")
			id := c.namedStart(name)
			switch scenario {
			case "competing":
				c.namedStart(name)
			case "omitted":
				c.namedStart(strings.Repeat("<界", 3000))
			case "stale", "truncated":
				c.saveSnapshot(cp, prefix+"B")
			}
			after := c.view("verify")
			if scenario == "truncated" && (*before.Source != *after.Source || !strings.Contains(strings.Join(after.Truncated, " "), "source.source_digest")) {
				t.Fatal("expected indistinguishable abbreviated source digests")
			}
			var returned int64
			if scenario == "returned" {
				returned = id
			}
			match := recoverNamedStep(before, after, name, returned)
			finish := scenario == "returned" || scenario == "lost"
			if finish && match != id || !finish && match != 0 {
				t.Fatal(match, id)
			}
			if match != 0 {
				c.run("step-finish", fmt.Sprint(match), "--outcome", "succeeded")
			}
			var starts, finishes int
			for _, row := range c.namedHistory("--commands").Commands.Rows {
				switch row.Command {
				case "step-start":
					starts++
				case "step-finish":
					finishes++
					if row.StepID == nil || *row.StepID != id || *row.StepID == older {
						t.Fatal(row)
					}
				}
			}
			expectedStarts := 3
			if scenario == "competing" || scenario == "omitted" {
				expectedStarts++
			}
			if starts != expectedStarts || (finishes == 1) != finish || finishes > 1 {
				t.Fatal(starts, finishes)
			}
		})
	}
}

func TestSessionContextVerifyNamedLegacy(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	claim := strings.TrimSpace(c.run("task-start", "1", "--actor", "tdd"))
	id := c.namedStart("implementation", "--task-id", "1")
	legacy := c.view("verify")
	legacy.View.Verify.NamedSteps = nil
	if recoverNamedStep(legacy, legacy, "implementation", 0) != 0 {
		t.Fatal("missing information identified a step")
	}
	// A retained ID and the scoped events can confirm the start and end.
	// History alone lacks the name needed to recover a lost ID.
	check := func(outcome string) {
		t.Helper()
		history := c.namedHistory("1")
		var started, finished int64
		var claimInvocation int64
		for _, event := range history.Events {
			if event.TaskID == nil || *event.TaskID != 1 || event.InvocationID <= 0 {
				t.Fatal(event)
			}
			if event.Kind == "task-started" {
				claimInvocation = event.InvocationID
			}
			if event.StepID == nil {
				continue
			}
			if fmt.Sprint(*event.StepID) == claim && event.InvocationID != claimInvocation {
				t.Fatal(event)
			}
			if *event.StepID != id {
				continue
			}
			if event.Kind == "step-started" && event.Actor == "" && event.InvocationID != claimInvocation {
				started = event.ID
			}
			if event.Kind == "step-finished" && event.Outcome == outcome {
				finished = event.ID
			}
		}
		if started == 0 || outcome == "" && finished != 0 || outcome != "" && finished <= started {
			t.Fatal(started, finished, outcome)
		}
	}
	check("")
	c.run("step-finish", fmt.Sprint(id), "--outcome", "interrupted")
	check("interrupted")
}

// This worker fixture assumes one controlled start. A matching name alone
// cannot establish ownership, even if the server returned a single match.
func recoverNamedStep(before, after rpc.SessionContext, name string, returned int64) int64 {
	for _, ctx := range []rpc.SessionContext{before, after} {
		// Equal abbreviated prefixes can mask a changed source.
		if slices.Contains(ctx.Truncated, "source.source_revision") || slices.Contains(ctx.Truncated, "source.source_digest") {
			return 0
		}
		if ctx.Approval == nil || *ctx.Approval != "approved" || ctx.Draft != nil || ctx.State != "open" || ctx.Source == nil || ctx.View.Verify.NamedSteps == nil || ctx.View.Omitted["named_steps.open"] != 0 {
			return 0
		}
	}
	if before.SessionID != after.SessionID || *before.Revision != *after.Revision || *before.Source != *after.Source {
		return 0
	}
	old := map[int64]bool{}
	for _, step := range before.View.Verify.NamedSteps.Open {
		old[step.StepID] = true
	}
	var match int64
	for _, step := range after.View.Verify.NamedSteps.Open {
		if !old[step.StepID] && step.Name == name && step.TaskID == nil && (returned == 0 || returned == step.StepID) {
			if match != 0 {
				return 0
			}
			match = step.StepID
		}
	}
	return match
}
